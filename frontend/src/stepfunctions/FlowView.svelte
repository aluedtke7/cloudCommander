<script lang="ts">
  import { tick } from "svelte";
  import type { Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Layout } from "./flow";
  import FlowGraph from "./FlowGraph.svelte";

  /** Shows a flow in the size that suits the space. */
  let {
    layout,
    steps,
    selected,
    whole,
    onselect,
    onopen,
  }: {
    layout: Layout;
    steps: Map<string, Step>;
    selected: string;
    /** Makes the whole flow visible, even if it gets hard to read. */
    whole: boolean;
    onselect: (step: string) => void;
    onopen: (id: string) => void;
  } = $props();

  const padding = 32;
  let element: HTMLElement | undefined;
  let width = $state(0);
  let height = $state(0);
  // Usually the flow fits the width and may scroll, so it stays readable.
  const scale = $derived.by(() => {
    if (!width || !layout.width) return 1;
    const [x, y] = [(width - padding) / layout.width, (height - padding) / layout.height];
    return Math.min(1, whole ? Math.max(0.3, Math.min(x, y)) : Math.max(0.55, x));
  });

  // Before, the flow does not have its final size.
  const measured = $derived(width > 0);

  async function showSelected() {
    await tick(); // a new scale is not drawn yet
    element?.querySelector(".selected")?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }

  // The user may have chosen the step in the list.
  $effect(() => {
    void whole;
    if (selected && measured) showSelected();
  });
</script>

<div class="graph" bind:this={element} bind:clientWidth={width} bind:clientHeight={height}>
  <div class="crop" style:width="{layout.width * scale}px" style:height="{layout.height * scale}px">
    <div class="scaled" style:transform="scale({scale})">
      <FlowGraph {layout} {steps} {selected} {onselect} {onopen} />
    </div>
  </div>
</div>

<style>
  .graph {
    flex: 1;
    min-width: 0;
    padding: 16px;
    box-sizing: border-box;
    overflow: auto;
    /* Otherwise a scroll bar changes the width, and with it the scale. */
    scrollbar-gutter: stable;
  }
  .crop {
    margin: 0 auto;
    overflow: hidden;
  }
  .scaled {
    transform-origin: 0 0;
  }
</style>
