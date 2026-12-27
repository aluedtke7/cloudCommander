<script lang="ts">
  import { t } from "./lib/preferences.svelte";
  import { narrowest, widest, type SidebarWidth } from "./lib/sidebarWidth.svelte";

  /** The right edge of the sidebar, which the user can drag. The sidebar begins at the left edge of the window. */
  let { sidebar, usual }: { sidebar: SidebarWidth; /** The width without a choice of the user. */ usual: number } = $props();

  const step = 16;
  const width = $derived(sidebar.value ?? usual);

  function drag(e: PointerEvent & { currentTarget: HTMLElement }) {
    if (e.currentTarget.hasPointerCapture(e.pointerId)) sidebar.change(e.clientX);
  }

  function press(e: KeyboardEvent) {
    const by = { ArrowLeft: -step, ArrowRight: step }[e.key];
    if (!by) return;
    e.preventDefault();
    sidebar.change(width + by);
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
  role="separator"
  tabindex="0"
  aria-orientation="vertical"
  aria-label={t("shell.sidebar.edge")}
  title={t("shell.sidebar.edge.hint")}
  aria-valuenow={width}
  aria-valuemin={narrowest}
  aria-valuemax={widest}
  onpointerdown={(e) => e.button === 0 && e.currentTarget.setPointerCapture(e.pointerId)}
  onpointermove={drag}
  ondblclick={() => sidebar.reset()}
  onkeydown={press}
></div>

<style>
  /* Lies over the line between the sidebar and the views, and takes no space. Most of it is on the right, to leave the scroll bar free. */
  div {
    position: relative;
    z-index: 4;
    width: 8px;
    margin: 0 -6px 0 -2px;
    flex: none;
    cursor: col-resize;
    touch-action: none;
    --wails-draggable: no-drag;
  }
</style>
