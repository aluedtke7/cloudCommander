<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import { onDestroy, onMount, type Snippet } from "svelte";
  import { compare } from "../stepfunctions/compare";
  import { readJson } from "../stepfunctions/json";
  import JsonRows from "../stepfunctions/JsonRows.svelte";
  import Button from "./Button.svelte";
  import { edges, fit, Floating } from "./floating.svelte";
  import { t } from "./preferences.svelte";
  import { withKeys } from "./shortcuts";

  /** Shows a text on top of the window, and JSON in a readable form. The user can move the window and change its size. */
  let {
    id,
    title,
    subtitle,
    text,
    json,
    before = "",
    after = "",
    exact = false,
    announce = false,
    onclose,
    children,
  }: {
    /** Another one if the window shows something else. */
    id: number | string;
    title: string;
    subtitle: string;
    text: string;
    /** The part of the text that is JSON, if there is one. */
    json?: string;
    before?: string;
    after?: string;
    /** Whether to copy the text as it is, even if the window shows it in another form. */
    exact?: boolean;
    /** Whether to read out the subtitle when it changes. */
    announce?: boolean;
    onclose: () => void;
    /** Shown in place of the text, as long as there is none. */
    children?: Snippet;
  } = $props();

  const titleId = $props.id();
  let dialog: HTMLDialogElement;
  /** The ID of what was copied last. */
  let copied = $state<number | string>();
  const rows = $derived(json === undefined ? undefined : compare(readJson(json)).rows);
  onMount(() => dialog.showModal());

  const floating = new Floating("json.window");
  onDestroy(() => floating.stop());
  let innerWidth = $state(window.innerWidth);
  let innerHeight = $state(window.innerHeight);
  const place = $derived(floating.rect && fit(floating.rect, { width: innerWidth, height: innerHeight }));

  async function copy() {
    const what = id;
    await Clipboard.SetText(rows && !exact ? rows.map((r) => r.left!.text).join("\n") : text);
    copied = what;
  }
</script>

<svelte:window bind:innerWidth bind:innerHeight />

<!-- Escape closes a modal dialog by itself. -->
<dialog
  bind:this={dialog}
  {onclose}
  aria-labelledby={titleId}
  class={{ placed: place }}
  style:left={place && `${place.x}px`}
  style:top={place && `${place.y}px`}
  style:width={place && `${place.width}px`}
  style:height={place && `${place.height}px`}
>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <h2 id={titleId} title={t("json.window")} onpointerdown={(e) => floating.press(e, "move", dialog)} ondblclick={() => floating.reset()}>{title} <small class="muted" role={announce ? "status" : undefined}>{subtitle}</small></h2>
  {#if children}
    <div class="scroll">{@render children()}</div>
  {:else}
    {#if before}<p class="muted">{before}</p>{/if}
    <!-- Everything begins at its top, with nothing folded. -->
    {#key id}
      <div class="scroll">
        {#if rows}<JsonRows {rows} />{:else}<pre>{text}</pre>{/if}
      </div>
    {/key}
    {#if after}<p class="muted">{after}</p>{/if}
  {/if}
  <footer>
    {#if !children}<Button onclick={copy}>{t(copied === id ? "data.copied" : "data.copy")}</Button>{/if}
    <!-- svelte-ignore a11y_autofocus -->
    <Button primary autofocus title={withKeys(t("button.done"), "cancel")} onclick={() => dialog.close()}>{t("button.done")}</Button>
  </footer>
  {#each edges as edge (edge)}
    <div class="edge {edge}" aria-hidden="true" onpointerdown={(e) => floating.press(e, edge, dialog)}></div>
  {/each}
</dialog>

<style>
  dialog {
    width: min(820px, 84vw);
    height: min(560px, 82vh); /* the same for every entry, or it would jump while stepping */
    box-sizing: border-box;
    padding: 16px;
    overflow: visible;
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
  dialog.placed {
    max-width: none;
    max-height: none;
    margin: 0;
  }
  h2 {
    flex: none;
    margin: -16px -16px 0;
    padding: 12px 16px;
    border-bottom: 1px solid var(--line);
    border-radius: var(--radius-panel) var(--radius-panel) 0 0;
    background: var(--panel);
    font-size: 15px;
    cursor: grab;
    touch-action: none;
  }
  h2:active {
    cursor: grabbing;
  }
  /* These reach over the border, or the round corners would be hard to hit. */
  .edge {
    --out: -5px;
    position: absolute;
    touch-action: none;
  }
  .n,
  .s {
    right: 12px;
    left: 12px;
    height: 10px;
    cursor: ns-resize;
  }
  .e,
  .w {
    top: 12px;
    bottom: 12px;
    width: 10px;
    cursor: ew-resize;
  }
  .ne,
  .nw,
  .se,
  .sw {
    width: 18px;
    height: 18px;
  }
  .n,
  .ne,
  .nw {
    top: var(--out);
  }
  .s,
  .se,
  .sw {
    bottom: var(--out);
  }
  .e,
  .ne,
  .se {
    right: var(--out);
  }
  .w,
  .nw,
  .sw {
    left: var(--out);
  }
  .ne,
  .sw {
    cursor: nesw-resize;
  }
  .nw,
  .se {
    cursor: nwse-resize;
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
