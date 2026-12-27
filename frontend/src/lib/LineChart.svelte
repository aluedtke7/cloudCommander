<script lang="ts" module>
  import type { Line } from "./chart";

  export type ChartSeries = Line & {
    name: string;
    /** A colour of its own. Otherwise, it gets the next one for charts. */
    color?: string;
    /** A class such as "stage-teal", for a line that has the colour of a stage. */
    stage?: string;
  };
  /** More colours could not be told apart. */
  const colors = 8;
  export const seriesColor = (n: number): string => (n < colors ? `var(--series-${n + 1})` : "var(--muted)");

  export type ChartMark = { value: number; label: string };
</script>

<script lang="ts">
  import { areaPath, linePath, stack, ticks, timeTicks, valueAt } from "./chart";
  import { decimal } from "./localized";
  import { preferences } from "./preferences.svelte";

  /** Shows how numbers with the same unit have changed. The legend names the values under the pointer. */
  let {
    series,
    start,
    end,
    label,
    height,
    marks = [],
    stacked = false,
    least,
    most,
    unit = "",
    pointed = $bindable(),
  }: {
    series: ChartSeries[];
    /** In milliseconds since 1970. */
    start: number;
    end: number;
    /** What the chart is about. */
    label: string;
    /** Without it, the chart is as high as its surroundings. */
    height?: number;
    /** Lines at important values, such as a threshold. */
    marks?: ChartMark[];
    stacked?: boolean;
    /** The ends of the axis, unless they follow from the values. */
    least?: number | null;
    most?: number | null;
    unit?: string;
    /** The time under the pointer. Charts next to each other may share it. */
    pointed?: number;
  } = $props();

  const id = $props.id();
  const edge = { left: 52, right: 14, top: 8, bottom: 20 };
  const day = 24 * 3_600_000;
  let width = $state(0);
  let room = $state(0);
  const tall = $derived(height ?? Math.max(60, room));

  const stacks = $derived(stacked ? stack(series) : undefined);
  const lines = $derived<Line[]>(stacks ?? series);
  const values = $derived([...lines.flatMap((l) => l.points.map((p) => p.value)), ...marks.map((m) => m.value)]);
  const lowest = $derived(least ?? values.reduce((a, b) => Math.min(a, b), 0));
  const highest = $derived(most ?? values.reduce((a, b) => Math.max(a, b), lowest));
  const axis = $derived(ticks(lowest, Math.max(lowest, highest), values.every(Number.isInteger)));
  const inner = $derived(Math.max(0, width - edge.left - edge.right));
  const x = $derived((at: number) => edge.left + ((at - start) / Math.max(1, end - start)) * inner);
  const y = $derived((value: number) => tall - edge.bottom - ((value - axis[0]) / (axis.at(-1)! - axis[0])) * (tall - edge.top - edge.bottom));

  const language = $derived(preferences.view.activeLanguage);
  const offset = $derived(-new Date(start).getTimezoneOffset() * 60_000);
  const times = $derived(timeTicks(start, end, Math.floor(inner / 64), offset).filter((at) => x(at) <= width - 20));
  const clock = (at: number) => new Date(at).toLocaleTimeString(language, { hour: "2-digit", minute: "2-digit" });
  const date = (at: number) => new Date(at).toLocaleDateString(language, { day: "2-digit", month: "2-digit" });
  const isMidnight = (at: number) => (at + offset) % day === 0;
  const colorOf = (s: ChartSeries, n: number) => s.color || (s.stage ? "var(--stage)" : seriesColor(n));
  const at = $derived(pointed !== undefined && pointed >= start && pointed <= end ? pointed : undefined);

  function point(e: PointerEvent & { currentTarget: SVGSVGElement }) {
    const share = (e.clientX - e.currentTarget.getBoundingClientRect().left - edge.left) / Math.max(1, inner);
    pointed = start + Math.min(1, Math.max(0, share)) * (end - start);
  }
</script>

<div class={["whole", { fills: height === undefined }]}>
  <div class="legend">
    {#each series as s, n (n)}
      {const value = $derived(at === undefined ? undefined : valueAt(s, at))}
      <span class={s.stage} title={s.name}><i style:background={colorOf(s, n)}></i><span>{s.name}</span>{#if at !== undefined}&nbsp;<strong>{value === undefined ? "–" : decimal(value) + unit}</strong>{/if}</span>
    {/each}
    {#if at !== undefined}<span class="muted">{end - start > day ? date(at) : ""} {clock(at)}</span>{/if}
  </div>
  <div class="chart" bind:clientWidth={width} bind:clientHeight={room}>
    <svg role="img" aria-label={label} {width} height={tall} onpointermove={point} onpointerleave={() => (pointed = undefined)}>
      <clipPath id="{id}-inside"><rect x={edge.left} y="0" width={inner + edge.right} height={tall - edge.bottom + 2} /></clipPath>
      {#each axis as value (value)}
        <path class="grid" d="M{edge.left} {y(value)}H{width - edge.right}" />
        <text x={edge.left - 7} y={y(value) + 4} text-anchor="end">{decimal(value)}</text>
      {/each}
      {#each times as t (t)}<text x={x(t)} y={tall - 5} text-anchor={x(t) < edge.left + 16 ? "start" : "middle"}>{end - start > day && isMidnight(t) ? date(t) : clock(t)}</text>{/each}
      <g clip-path="url(#{id}-inside)">
        {#each stacks ?? [] as { points, base }, n (n)}<g class={series[n].stage}><path class="area" style:fill={colorOf(series[n], n)} d={areaPath(points, base, x, y)} /></g>{/each}
        {#each marks as { value, label }, n (n)}
          <path class="mark" d="M{edge.left} {y(value)}H{width - edge.right}" />
          <text x={width - edge.right} y={y(value) - 5 < 10 ? y(value) + 13 : y(value) - 5} text-anchor="end">{label ? `${label} ` : ""}{decimal(value)}</text>
        {/each}
        {#if at !== undefined}<path class="pointer" d="M{x(at)} {edge.top}V{tall - edge.bottom}" />{/if}
        {#each lines as line, n (n)}
          <g class={series[n].stage}>
            <path class="line" style:stroke={colorOf(series[n], n)} d={linePath(line, x, y)} />
          </g>
        {/each}
      </g>
    </svg>
  </div>
</div>

<style>
  .whole {
    min-width: 0;
  }
  .fills {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .fills .chart {
    flex: 1;
    min-height: 0;
  }
  .legend {
    max-height: 3.2em;
    flex: none;
    padding: 6px 12px 0;
    display: flex;
    flex-wrap: wrap;
    gap: 2px 14px;
    overflow: auto;
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }
  .legend > span {
    min-width: 0;
    max-width: 100%;
    display: inline-flex;
    align-items: center;
    white-space: nowrap;
  }
  .legend span > span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  i {
    flex: none;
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
  .mark {
    stroke: var(--muted);
    stroke-width: 1.5;
    stroke-dasharray: 6 4;
  }
  .line {
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .area {
    opacity: 0.18;
  }
  text {
    fill: var(--muted);
    font-size: 11px;
  }
</style>
