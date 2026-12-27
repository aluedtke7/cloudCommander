<script lang="ts">
  import { linePath, ticks } from "./chart";
  import { number } from "./localized";
  import { preferences } from "./preferences.svelte";

  /** Shows how up to two numbers with the same unit have changed. The legend names the values under the pointer. */
  let {
    series,
    start,
    step,
    label,
    height = 130,
  }: {
    series: { name: string; values: (number | null)[] }[];
    start: Date;
    /** The seconds between two values. */
    step: number;
    /** What the chart is about. */
    label: string;
    height?: number;
  } = $props();

  const edge = { left: 44, right: 14, top: 8, bottom: 20 };
  let width = $state(0);
  let pointed = $state<number>();

  const count = $derived(Math.max(2, ...series.map((s) => s.values.length)));
  const axis = $derived(ticks(Math.max(0, ...series.flatMap((s) => s.values.map((v) => v ?? 0)))));
  const inner = $derived(Math.max(0, width - edge.left - edge.right));
  const x = $derived((i: number) => edge.left + (i * inner) / (count - 1));
  const y = $derived((value: number) => height - edge.bottom - (value / axis.at(-1)!) * (height - edge.top - edge.bottom));
  const timeAt = (i: number) => new Date(start.getTime() + i * step * 1000).toLocaleTimeString(preferences.view.activeLanguage, { hour: "2-digit", minute: "2-digit" });
  /** Every so many values have a time, so that they do not touch. */
  const every = $derived(Math.max(1, Math.ceil((count * 64) / Math.max(1, inner) / 6) * 6));
  const times = $derived(Array.from({ length: Math.ceil(count / every) }, (_, n) => n * every).filter((i) => x(i) <= width - 40));

  function point(e: PointerEvent & { currentTarget: SVGSVGElement }) {
    const i = Math.round(((e.clientX - e.currentTarget.getBoundingClientRect().left - edge.left) / Math.max(1, inner)) * (count - 1));
    pointed = Math.min(count - 1, Math.max(0, i));
  }
</script>

<div class="legend">
  {#each series as { name, values }, n (name)}
    <span><i style:background="var(--series-{n + 1})"></i>{name}{#if pointed !== undefined}&nbsp;<strong>{values[pointed] == null ? "–" : number(values[pointed]!)}</strong>{/if}</span>
  {/each}
  {#if pointed !== undefined}<span class="muted">{timeAt(pointed)}</span>{/if}
</div>
<div class="chart" bind:clientWidth={width}>
  <svg role="img" aria-label={label} {width} {height} onpointermove={point} onpointerleave={() => (pointed = undefined)}>
    {#each axis as value (value)}
      <path class="grid" d="M{edge.left} {y(value)}H{width - edge.right}" />
      <text x={edge.left - 7} y={y(value) + 4} text-anchor="end">{number(value)}</text>
    {/each}
    {#each times as i (i)}<text x={x(i)} y={height - 5} text-anchor={i ? "middle" : "start"}>{timeAt(i)}</text>{/each}
    {#if pointed !== undefined}<path class="pointer" d="M{x(pointed)} {edge.top}V{height - edge.bottom}" />{/if}
    {#each series as { name, values }, n (name)}
      <path class="line" style:stroke="var(--series-{n + 1})" d={linePath(values, x, y)} />
      {#if pointed !== undefined && values[pointed] != null}<circle cx={x(pointed)} cy={y(values[pointed]!)} r="4" style:fill="var(--series-{n + 1})" />{/if}
    {/each}
  </svg>
</div>

<style>
  .legend {
    padding: 8px 12px 0;
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }
  .legend span {
    display: inline-flex;
    align-items: center;
  }
  i {
    width: 12px;
    height: 2px;
    margin-right: 6px;
  }
  .chart {
    min-width: 0;
    overflow: hidden;
  }
  svg {
    display: block;
  }
  path {
    fill: none;
  }
  .grid {
    stroke: var(--line);
  }
  .pointer {
    stroke: var(--muted);
  }
  .line {
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  circle {
    stroke: var(--bg);
    stroke-width: 2;
  }
  text {
    fill: var(--muted);
    font-size: 11px;
  }
</style>
