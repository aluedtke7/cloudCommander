<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import { onMount } from "svelte";
  import Button from "../lib/Button.svelte";
  import { t } from "../lib/preferences.svelte";
  import { compare } from "../stepfunctions/compare";
  import { readJson } from "../stepfunctions/json";
  import JsonRows from "../stepfunctions/JsonRows.svelte";
  import type { EntryJson } from "./entryJson";

  /** Shows the JSON of a log entry in a readable form, on top of the window. */
  let { entry, time, onclose }: { entry: EntryJson; time: string; onclose: () => void } = $props();

  let dialog: HTMLDialogElement;
  let copied = $state(false);
  const { rows } = $derived(compare(readJson(entry.json)));
  onMount(() => dialog.showModal());

  async function copy() {
    await Clipboard.SetText(rows.map((r) => r.left!.text).join("\n"));
    copied = true;
  }
</script>

<!-- Escape closes a modal dialog by itself. -->
<dialog bind:this={dialog} {onclose} aria-labelledby="json-title">
  <h2 id="json-title">{t("json.title")} <small class="muted">{time}</small></h2>
  {#if entry.before}<p class="muted">{entry.before}</p>{/if}
  <div class="scroll"><JsonRows {rows} /></div>
  {#if entry.after}<p class="muted">{entry.after}</p>{/if}
  <footer>
    <Button onclick={copy}>{t(copied ? "data.copied" : "data.copy")}</Button>
    <!-- svelte-ignore a11y_autofocus -->
    <Button primary autofocus onclick={() => dialog.close()}>{t("button.done")}</Button>
  </footer>
</dialog>

<style>
  dialog {
    width: min(820px, 84vw);
    max-height: 82vh;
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
  footer {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
