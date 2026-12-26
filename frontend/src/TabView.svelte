<script lang="ts">
  import { areasOf, dividersOf, limitRatio, type Area, type Divider } from "./lib/layout";
  import { t } from "./lib/preferences.svelte";
  import { workspace, type Pane, type Tab } from "./lib/workspace.svelte";
  import PaneView from "./PaneView.svelte";

  /** The views of a tab. It stays as it is while another tab is shown. */
  let { tab }: { tab: Tab } = $props();

  const step = 0.05;
  let element: HTMLElement;

  // Always in the same order in the document: views that move there lose their scroll position.
  const panes = $derived(areasOf(tab.layout).sort((a, b) => a.view.id - b.view.id));
  const dividers = $derived(dividersOf(tab.layout));

  const percent = (part: number) => `${part * 100}%`;
  const place = ({ x, y, width, height }: Area) =>
    `left: ${percent(x)}; top: ${percent(y)}; width: ${percent(width)}; height: ${percent(height)}`;

  /** The line between both parts of a split. */
  function lineOf({ split: { direction, ratio }, area }: Divider<Pane>): string {
    return direction === "right"
      ? place({ ...area, x: area.x + area.width * ratio, width: 0 })
      : place({ ...area, y: area.y + area.height * ratio, height: 0 });
  }

  function resize({ path, split, area }: Divider<Pane>, ratio: number) {
    const size = split.direction === "right" ? area.width * element.clientWidth : area.height * element.clientHeight;
    tab.resize(path, limitRatio(split, ratio, size));
  }

  function drag(e: PointerEvent, divider: Divider<Pane>) {
    if (!(e.currentTarget as HTMLElement).hasPointerCapture(e.pointerId)) return;
    const { left, top, width, height } = element.getBoundingClientRect();
    const { split, area } = divider;
    const ratio =
      split.direction === "right"
        ? ((e.clientX - left) / width - area.x) / area.width
        : ((e.clientY - top) / height - area.y) / area.height;
    resize(divider, ratio);
  }

  function press(e: KeyboardEvent, divider: Divider<Pane>) {
    const [less, more] = divider.split.direction === "right" ? ["ArrowLeft", "ArrowRight"] : ["ArrowUp", "ArrowDown"];
    const by = { [less]: -step, [more]: step }[e.key];
    if (!by) return;
    e.preventDefault();
    resize(divider, divider.split.ratio + by);
  }
</script>

<div class={["tab", { hidden: tab !== workspace.tab }]} bind:this={element}>
  {#each panes as { view: pane, area } (pane.id)}
    <div class="pane" data-pane={pane.id} style={place(area)}><PaneView {pane} /></div>
  {/each}
  {#each dividers as divider (divider.path)}
    {const { direction, ratio } = $derived(divider.split)}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <div
      class={["divider", direction]}
      style={lineOf(divider)}
      role="separator"
      tabindex="0"
      aria-orientation={direction === "right" ? "vertical" : "horizontal"}
      aria-label={t("shell.divider")}
      aria-valuenow={Math.round(ratio * 100)}
      onpointerdown={(e) => e.currentTarget.setPointerCapture(e.pointerId)}
      onpointermove={(e) => drag(e, divider)}
      ondblclick={() => resize(divider, 0.5)}
      onkeydown={(e) => press(e, divider)}
    ></div>
  {/each}
</div>

<style>
  .tab {
    position: absolute;
    inset: 0;
  }
  /* Keeps the size, so that scroll positions and measured widths stay right. */
  .hidden {
    visibility: hidden;
  }
  .pane {
    position: absolute;
    display: flex;
    overflow: hidden;
  }
  .divider {
    position: absolute;
    z-index: 3;
    touch-action: none;
  }
  .divider.right {
    border-left: 1px solid var(--line);
    cursor: col-resize;
  }
  .divider.down {
    border-top: 1px solid var(--line);
    cursor: row-resize;
  }
  /* Easier to hit than a thin line. */
  .divider::before {
    content: "";
    position: absolute;
    inset: 0 -4px;
  }
  .divider.down::before {
    inset: -4px 0;
  }
</style>
