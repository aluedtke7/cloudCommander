<script lang="ts">
  import { Browser } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import Icon from "../lib/Icon.svelte";
  import PeriodForm from "../lib/PeriodForm.svelte";
  import { Polled } from "../lib/polled.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import RangePicker from "./RangePicker.svelte";
  import { changeRange, loadRange, rangeOf } from "./ranges.svelte";
  import { boundsOf, consoleUrl, endOfMinute, inReadingOrder, isCustom } from "./widgets";
  import WidgetPanel from "./WidgetPanel.svelte";

  /** Shows a dashboard of CloudWatch. It can only be changed in the AWS console. */
  let { stage, name }: { stage: Stage; name: string } = $props();

  const pane = usePane();
  // The parent creates a new view for every dashboard.
  // svelte-ignore state_referenced_locally
  const range = rangeOf(stage.id);
  const dashboard = new Polled(
    () => Service.Dashboard(stage.id, name),
    () => 300_000,
  );
  untrack(() => {
    loadRange(pane.tab, stage.id).finally(() => (ready = true));
    dashboard.refresh();
  });
  onDestroy(() => dashboard.stop());

  /** Whether the period is final. Next to another dashboard, that one decides, and widgets must not ask AWS twice. */
  let ready = $state(false);
  /** Counts how often the user wanted new numbers. */
  let round = $state(0);
  let choosing = $state(false);
  const url = $derived(consoleUrl(stage.region, name));
  const widgets = $derived(inReadingOrder(dashboard.value?.widgets ?? []));

  function refresh() {
    round++;
    dashboard.refresh();
  }
  function applyPeriod(from: string, to: string) {
    choosing = false;
    changeRange(pane.tab, { from, to: endOfMinute(to) });
  }
  function choose(hours: number) {
    choosing = false;
    changeRange(pane.tab, { hours, from: null, to: null });
  }
</script>

<div class="view">
  <ViewHeader {stage} title={name} resource={resourceOf({ stageId: stage.id, view: "dashboard", dashboard: name })}>
    {#snippet actions()}
      {#if range.value}<RangePicker range={range.value} custom={choosing} small={pane.tab.split} onchoose={choose} oncustom={() => (choosing = true)} />{/if}
      <Button title={t("dashboard.edit.note")} onclick={() => Browser.OpenURL(url)}><Icon name="window" />{t("dashboard.edit")}</Button>
      <Button disabled={dashboard.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if range.value && (choosing || isCustom(range.value))}
    <div class="period"><PeriodForm {...boundsOf(range.value, Date.now())} onapply={applyPeriod} /></div>
  {/if}
  {#if range.error}<Problem error={range.error} retry={() => range.change({})} />{/if}
  {#if dashboard.error}<Problem error={dashboard.error} retry={() => dashboard.refresh()} />{/if}
  {#if dashboard.value?.variables}<p class="muted">{t("dashboard.variables")}</p>{/if}
  {#if dashboard.value && range.value && ready}
    <div class="grid">
      {#each widgets as widget, i (i)}
        <div class="place" style:--x={widget.x + 1} style:--y={widget.y + 1} style:--width={widget.width} style:--height={widget.height} style:--narrow={widget.width <= 8 ? 1 : 2}>
          <WidgetPanel {stage} {widget} dashboard={name} range={range.value} {round} {url} />
        </div>
      {:else}
        <p class="muted">{t("dashboard.empty")}</p>
      {/each}
    </div>
  {:else if !dashboard.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
    overflow: auto;
  }
  /* Like in CloudWatch: 24 columns, and rows of a fixed height. */
  .grid {
    flex: none;
    display: grid;
    grid-template-columns: repeat(24, minmax(0, 1fr));
    grid-auto-rows: 34px;
    gap: 10px;
  }
  .place {
    grid-column: var(--x) / span var(--width);
    grid-row: var(--y) / span var(--height);
    min-width: 0;
    min-height: 0;
    display: flex;
  }
  .period {
    flex: none;
  }
  .period :global(form) {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .grid > p {
    grid-column: 1 / -1;
  }
  /* Next to another dashboard, there is only room for two widgets in a row. */
  @container (width < 900px) {
    .grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .place {
      grid-column: auto / span var(--narrow);
      grid-row: auto / span var(--height);
    }
  }
</style>
