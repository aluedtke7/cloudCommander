<script lang="ts">
  import { t } from "./lib/preferences.svelte";
  import { workspace, type Tab } from "./lib/workspace.svelte";
  import PaneView from "./PaneView.svelte";

  /** A tab with one view, or two side by side. It stays as it is while another tab is shown. */
  let { tab }: { tab: Tab } = $props();

  const [narrowest, step] = [0.25, 0.05];
  let element: HTMLElement;

  function resize(ratio: number) {
    tab.ratio = Math.min(1 - narrowest, Math.max(narrowest, ratio));
  }

  function drag(e: PointerEvent) {
    if (!(e.currentTarget as HTMLElement).hasPointerCapture(e.pointerId)) return;
    const { left, width } = element.getBoundingClientRect();
    resize((e.clientX - left) / width);
  }

  function press(e: KeyboardEvent) {
    const by = { ArrowLeft: -step, ArrowRight: step }[e.key];
    if (by) resize(tab.ratio + by);
  }
</script>

<div class={["tab", { hidden: tab !== workspace.tab }]} bind:this={element}>
  {#each tab.panes as pane, i (pane.id)}
    {#if i}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div
        class="divider"
        role="separator"
        tabindex="0"
        aria-orientation="vertical"
        aria-label={t("shell.divider")}
        aria-valuenow={Math.round(tab.ratio * 100)}
        onpointerdown={(e) => e.currentTarget.setPointerCapture(e.pointerId)}
        onpointermove={drag}
        ondblclick={() => resize(0.5)}
        onkeydown={press}
      ></div>
    {/if}
    <div class="pane" style:flex-grow={tab.split ? (i ? 1 - tab.ratio : tab.ratio) : 1}><PaneView {pane} /></div>
  {/each}
</div>

<style>
  .tab {
    position: absolute;
    inset: 0;
    display: flex;
  }
  /* Keeps the size, so that scroll positions and measured widths stay right. */
  .hidden {
    visibility: hidden;
  }
  .pane {
    min-width: 0;
    flex-basis: 0;
    display: flex;
  }
  .divider {
    position: relative;
    width: 1px;
    flex: none;
    background: var(--line);
    cursor: col-resize;
    touch-action: none;
  }
  /* Easier to hit than a thin line. */
  .divider::before {
    content: "";
    position: absolute;
    z-index: 3;
    inset: 0 -4px;
  }
</style>
