<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Series, type Widget } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import LineChart, { seriesColor, type ChartSeries } from "../lib/LineChart.svelte";
  import { decimal } from "../lib/localized";
  import { Polled } from "../lib/polled.svelte";
  import { t } from "../lib/preferences.svelte";
  import Sparkline from "../lib/Sparkline.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { pointerOf } from "./ranges.svelte";
  import { onceVisible } from "./visible";
  import { latest, lookOf } from "./widgets";

  /** Shows the metrics of a widget. A higher round makes it ask for new numbers. */
  let { stage, widget, range, round }: { stage: Stage; widget: Widget; range: Range; round: number } = $props();

  const pointer = pointerOf(usePane().tab);
  const chart = new Polled(
    () => Service.Numbers(stage.id, widget, range),
    () => 300_000, // AWS charges for every number
  );
  onDestroy(() => chart.stop());
  let seen = $state(false);
  /** Reading the dashboard again creates the same widget anew. */
  const content = $derived(JSON.stringify(widget));
  $effect(() => {
    void [round, range, content];
    if (seen) untrack(() => chart.refresh());
  });

  const look = $derived(lookOf(widget));
  const series = $derived(chart.value?.series ?? []);
  const lines = $derived(chart.value?.lines ?? []);
  const empty = $derived(!series.some((s) => s.points?.length));
  const notes = $derived([...new Set(series.map((s) => s.note).filter(Boolean))].join("\n"));
  /** Two scales in one chart mislead, so each axis gets a chart of its own. */
  const axes = $derived(
    [{ axis: widget.axes.left, right: false }, { axis: widget.axes.right, right: true }]
      .map(({ axis, right }) => ({ axis, series: series.map(toLine).filter((_, i) => series[i].right === right), marks: lines.filter((l) => l.right === right) }))
      .filter((a) => a.series.length),
  );
  /** Both charts count the colours together, so that no two lines look the same. */
  const toLine = (s: Series, i: number): ChartSeries => ({ name: s.label, color: /^#[0-9a-f]{6}$/i.test(s.color) ? s.color : seriesColor(i), step: s.step, points: s.points ?? [] });
  const highest = $derived(Math.max(0, ...series.map((s) => latest(s) ?? 0)));
</script>

<div class="metrics" title={notes || undefined} {@attach onceVisible(() => (seen = true))}>
  {#if chart.error}
    <p class="problem" role="alert">{chart.error} <Button onclick={() => chart.refresh()}>{t("problem.retry")}</Button></p>
  {:else if !chart.value}
    <p class="muted">{t("list.loading")}</p>
  {:else if empty}
    <p class="muted">{t("widget.noData")}</p>
  {:else if look === "numbers"}
    <div class="numbers">
      {#each series as s, i (i)}
        <div>
          <span class="muted">{s.label}</span>
          <span class="value">
            <strong>{latest(s) === undefined ? "–" : decimal(latest(s)!)}</strong>
            {#if (s.points?.length ?? 0) > 1}<Sparkline values={s.points!.map((p) => p.value)} label={s.label} width={84} height={24} />{/if}
          </span>
        </div>
      {/each}
    </div>
  {:else if look === "bars"}
    <dl>
      {#each series as s, i (i)}
        <dt title={s.label}>{s.label}</dt>
        <dd><i style:width="{highest ? Math.max(0, (100 * (latest(s) ?? 0)) / highest) : 0}%"></i></dd>
        <dd class="number">{latest(s) === undefined ? "–" : decimal(latest(s)!)}</dd>
      {/each}
    </dl>
  {:else}
    {#each axes as { axis, series, marks }, i (i)}
      {#if axis.label}<small class="muted">{axis.label}</small>{/if}
      <LineChart
        {series}
        start={chart.value.start}
        end={chart.value.end}
        label={widget.title || series.map((s) => s.name).join(", ")}
        {marks}
        stacked={widget.stacked}
        least={axis.min}
        most={axis.max}
        bind:pointed={() => pointer.at, (at) => (pointer.at = at)}
      />
    {/each}
  {/if}
</div>

<style>
  .metrics {
    flex: 1;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: auto;
  }
  p {
    padding: 10px 14px;
    overflow-wrap: anywhere;
  }
  .problem {
    color: var(--bad);
  }
  small {
    padding: 4px 12px 0;
    font-size: 11px;
  }
  .numbers {
    flex: 1;
    padding: 6px 14px;
    display: flex;
    flex-wrap: wrap;
    align-content: center;
    gap: 8px 28px;
  }
  .numbers > div {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .value {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .numbers strong {
    font-size: var(--title-size);
    line-height: 1.3;
  }
  dl {
    margin: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr) auto;
    align-items: center;
    gap: 6px 10px;
  }
  dt {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  dd {
    margin: 0;
  }
  .number {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  i {
    min-width: 1px;
    height: 12px;
    display: block;
    border-radius: 0 4px 4px 0;
    background: var(--series-1);
  }
</style>
