<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import { onMount } from "svelte";
  import Button from "../lib/Button.svelte";
  import { t } from "../lib/preferences.svelte";
  import { compare } from "../stepfunctions/compare";
  import { readJson } from "../stepfunctions/json";
  import JsonRows from "../stepfunctions/JsonRows.svelte";
  import { findJson } from "./entryJson";
  import type { LogLine } from "./lines";

  /** Shows the JSON of a log entry in a readable form, on top of the window. Entries without JSON are shown as they are. */
  let {
    line,
    time,
    onstep,
    onclose,
  }: {
    line: LogLine;
    time: string;
    /** The user wants to see the previous or next entry. */
    onstep: (direction: 1 | -1) => void;
    onclose: () => void;
  } = $props();

  let dialog: HTMLDialogElement;
  /** The ID of the entry that was copied last. */
  let copied = $state<number>();
  const entry = $derived(findJson(line.message));
  const rows = $derived(entry && compare(readJson(entry.json)).rows);
  onMount(() => dialog.showModal());

  async function copy() {
    const { id, message } = line;
    await Clipboard.SetText(rows ? rows.map((r) => r.left!.text).join("\n") : message);
    copied = id;
  }

  function step(e: KeyboardEvent) {
    if (e.shiftKey || e.altKey || e.ctrlKey || e.metaKey) return;
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault(); // or the text scrolls as well
    onstep(e.key === "ArrowDown" ? 1 : -1);
  }
</script>

<svelte:window onkeydown={step} />

<!-- Escape closes a modal dialog by itself. -->
<dialog bind:this={dialog} {onclose} aria-labelledby="json-title">
  <h2 id="json-title">{t(entry ? "json.title" : "json.none")} <small class="muted" role="status">{time}</small></h2>
  {#if entry?.before}<p class="muted">{entry.before}</p>{/if}
  <!-- Every entry begins at its top, with nothing folded. -->
  {#key line.id}
    <div class="scroll">
      {#if rows}<JsonRows {rows} />{:else}<pre>{line.message}</pre>{/if}
    </div>
  {/key}
  {#if entry?.after}<p class="muted">{entry.after}</p>{/if}
  <footer>
    <Button onclick={copy}>{t(copied === line.id ? "data.copied" : "data.copy")}</Button>
    <!-- svelte-ignore a11y_autofocus -->
    <Button primary autofocus onclick={() => dialog.close()}>{t("button.done")}</Button>
  </footer>
</dialog>

<style>
  dialog {
    width: min(820px, 84vw);
    height: min(560px, 82vh); /* the same for every entry, or it would jump while stepping */
    box-sizing: border-box;
    padding: 16px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
    color: var(--text);
    box-shadow: 0 16px 48px rgb(0 0 0 / 0.3);
  }
  dialog[open] {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 0.28);
  }
  h2 {
    font-size: 15px;
  }
  small {
    font-weight: 400;
  }
  .scroll {
    flex: 1;
    min-height: 60px;
    overflow: auto;
    border: 1px solid var(--line);
    border-radius: var(--radius);
  }
  p {
    max-height: 5.8em;
    overflow: auto;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  pre {
    margin: 0;
    padding: 8px 12px;
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  footer {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
