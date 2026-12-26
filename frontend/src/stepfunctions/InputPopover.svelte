<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Execution } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { Loader } from "../lib/loader.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { compare } from "./compare";
  import type { Hover, Point } from "./hover.svelte";
  import { readJson } from "./json";
  import JsonRows from "./JsonRows.svelte";

  /** The input of an execution, beside the pointer. */
  let {
    stage,
    execution,
    at,
    hover,
  }: { stage: Stage; execution: Execution; at: Point; hover: Hover<string> } = $props();

  const maxWidth = 480;
  /** Keeps the pointer outside, so that it still reaches the rows above and below. */
  const gap = 16;
  /** To the edges of the window. */
  const margin = 8;

  let windowWidth = $state(0);
  let windowHeight = $state(0);
  let height = $state(0);
  let element: HTMLElement;

  const arn = $derived(execution.arn);
  const input = new Loader<string>();
  onDestroy(() => input.cancel());
  $effect(() => {
    void arn;
    untrack(load);
  });

  function load() {
    input.load(Service.ExecutionInput(stage.id, arn));
  }

  function contains(event: MouseEvent): boolean {
    return element.contains(event.target as Node);
  }

  function onmouseup(event: MouseEvent) {
    // Selected text stays until a click beside it, so that the user can copy it.
    if (!getSelection()?.isCollapsed) return;
    hover.release();
    if (!contains(event)) hover.leave();
  }

  const rows = $derived(input.value ? compare(readJson(input.value)).rows : []);
  const [roomLeft, roomRight] = $derived([at.x - gap - margin, windowWidth - at.x - gap - margin]);
  const width = $derived(Math.min(maxWidth, Math.max(roomLeft, roomRight)));
  const left = $derived(roomRight >= width ? at.x + gap : at.x - gap - width);
  const top = $derived(Math.max(margin, Math.min(at.y - gap, windowHeight - height - margin)));
</script>

<svelte:window
  bind:innerWidth={windowWidth}
  bind:innerHeight={windowHeight}
  onkeydown={(e) => e.key === "Escape" && hover.dismiss(arn)}
  onmousedown={(e) => (contains(e) ? hover.hold() : hover.close())}
  {onmouseup}
/>

<div
  class="popover"
  role="group"
  aria-label={t("data.input")}
  style:left="{left}px"
  style:top="{top}px"
  style:width="{width}px"
  bind:offsetHeight={height}
  bind:this={element}
  onmouseenter={() => hover.stay()}
  onmouseleave={() => hover.leave()}
>
  <header>
    <strong>{execution.name}</strong>
    <span class="muted">{new Date(execution.started).toLocaleString(preferences.view.activeLanguage)}</span>
  </header>
  {#if input.error}
    <Problem error={input.error} retry={load} />
  {:else if input.value === undefined}
    <p role="status">{t("list.loading")}</p>
  {:else if input.value}
    {#key arn}<div class="scroll"><JsonRows {rows} /></div>{/key}
  {:else}
    <p>{t("data.none.input")}</p>
  {/if}
</div>

<style>
  .popover {
    position: fixed;
    z-index: 10;
    max-height: min(420px, 70vh);
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
    box-shadow: 0 8px 28px rgb(0 0 0 / 0.25);
  }
  header {
    flex: none;
    padding: 7px 12px;
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 2px 12px;
    border-bottom: 1px solid var(--line);
    font-size: 11px;
    user-select: text;
    -webkit-user-select: text;
  }
  strong {
    font-family: var(--mono);
    overflow-wrap: anywhere;
  }
  .scroll {
    min-height: 0;
    overflow: auto;
  }
  p {
    padding: 10px 12px;
    color: var(--muted);
  }
</style>
