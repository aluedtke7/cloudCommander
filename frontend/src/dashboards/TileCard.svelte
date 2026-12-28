<script lang="ts">
  import { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service as Catalog, type Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
  import { Service, TileKind, TileView, type Alarm, type Tile, type Trend } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import { Service as Containers } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { Service as Logs, type Page } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/logs";
  import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
  import { State } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import type { Execution } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { ExecutionStatus } from "../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types";
  import { dateTime, errorText, milliseconds, shortName } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import LineChart from "../lib/LineChart.svelte";
  import { number, percent, rangeText } from "../lib/localized";
  import { boundsOf } from "../lib/period";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import { follow } from "../lib/rowKeys.svelte";
  import { routeTo } from "../lib/routes";
  import Sparkline from "../lib/Sparkline.svelte";
  import { stages } from "../lib/stages.svelte";
  import StageTag from "../lib/StageTag.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { usePane, workspace } from "../lib/workspace.svelte";
  import JsonDialog from "../logs/JsonDialog.svelte";
  import { clean, level } from "../logs/lines";
  import { span } from "../sqs/queues";
  import AlarmTable from "./AlarmTable.svelte";
  import MetricWidget from "./MetricWidget.svelte";
  import { pointerOf } from "./ranges.svelte";
  import AlarmWidget from "./AlarmWidget.svelte";
  import { Entries, withIds } from "./entries.svelte";
  import { executionsIn } from "./failures";
  import { iconOf, isBad, kinds } from "./tiles";

  /** Shows a tile of a dashboard of the user. A higher round makes it ask for news. */
  let { tile, range: given, round }: { tile: Tile; range: Range; round: number } = $props();

  // It is part of a dashboard, which is another object after every change. Only another period needs new numbers.
  const { hours, from, to } = $derived(given);
  const range = $derived<Range>({ hours, from, to });

  /** What a stage says. Without a resource, it has none of that name. */
  type Part = { stage: Stage; resource?: Resource; error?: string; trend?: Trend; running?: [number, number]; alarms?: Alarm[]; executions?: Execution[]; page?: Page };

  /** Go returns no more lines than that. */
  const mostLines = 50;
  const pane = usePane();
  const pointer = pointerOf(pane.tab);
  const language = $derived(preferences.view.activeLanguage);
  const views = $derived((tile.stages ?? []).flatMap((id) => stages.views.filter((v) => v.stage.id === id)));
  const signedIn = $derived(views.filter((v) => v.status.state === State.StateSignedIn).map((v) => v.stage));
  const missing = $derived(views.filter((v) => v.status.state !== State.StateSignedIn).map((v) => v.stage.name));
  const isWidget = $derived(tile.kind === TileKind.TileWidget);
  const costs = $derived(!!kinds[tile.kind]?.metrics.length && tile.metric !== "tasks");

  const parts = new Polled(
    () => CancellablePromise.all(signedIn.map(ask)),
    () => (costs ? 300_000 : 60_000), // AWS charges for numbers of CloudWatch
  );
  onDestroy(() => {
    parts.stop();
    entries.leave();
  });
  /** What the answers depend on. The title or the width do not matter. */
  const question = $derived(JSON.stringify([tile.kind, tile.resource, tile.metric, range, round, signedIn.map((s) => [s.id, s.accountId, s.region])]));
  $effect(() => {
    void question;
    if (!isWidget) untrack(() => parts.refresh());
  });

  /** Asks a stage. A problem there must not hide the others. */
  function ask(stage: Stage): CancellablePromise<Part> {
    const { resource } = tile;
    const answer: CancellablePromise<Part> = resource
      ? Catalog.Counterpart(stage.id, resource).then((match) => (match.found ? read(stage, match.resource) : { stage }))
      : Service.AllAlarms(stage.id).then((alarms) => ({ stage, alarms: alarms ?? [] }));
    return answer.catch((e): Part => ({ stage, error: errorText(e) }));
  }

  function read(stage: Stage, resource: Resource): CancellablePromise<Part> {
    const since = boundsOf(range, Date.now()).from.toISOString();
    switch (tile.kind) {
      case TileKind.TileLogs:
        return Logs.Problems(stage.id, resource.id, range).then((page) => ({ stage, resource, page }));
      case TileKind.TileExecutions:
        return CancellablePromise.all(
          [ExecutionStatus.ExecutionStatusFailed, ExecutionStatus.ExecutionStatusTimedOut].map((status) => executionsIn(stage.id, resource.id, status, since, to)),
        ).then((found) => ({ stage, resource, executions: found.flat() }));
      default:
        if (tile.metric === "tasks") return Containers.Details(stage.id, resource.parent, resource.id).then(({ info }) => ({ stage, resource, running: [info.running, info.desired] }));
        return Service.Trend(stage.id, tile.kind, resource, tile.metric, range).then((trend) => ({ stage, resource, trend }));
    }
  }

  const known = $derived(parts.value ?? []);
  const failed = $derived(known.filter((p) => p.error));
  const without = $derived(known.filter((p) => tile.resource && !p.error && !p.resource).map((p) => p.stage.name));

  function text(value: number): string {
    if (tile.metric === "p95") return milliseconds(value, language);
    if (tile.metric === "age") return span(value, language);
    if (tile.metric === "cpu" || tile.metric === "memory") return percent(value);
    return number(Math.round(value));
  }

  const trends = $derived(known.flatMap((p) => (p.trend ? [{ ...p, trend: p.trend }] : [])));
  const alarms = $derived(known.flatMap(({ stage, alarms }) => (alarms ?? []).map((alarm) => ({ stage, alarm }))));
  const ringing = $derived(alarms.filter(({ alarm }) => alarm.state === "ALARM"));
  /** Those that ring come first, whatever stage they are from. */
  const listed = $derived([...ringing, ...alarms.filter(({ alarm }) => alarm.state !== "ALARM")].slice(0, 100));
  const executions = $derived(
    known.flatMap(({ stage, executions }) => (executions ?? []).map((execution) => ({ stage, execution }))).sort((a, b) => b.execution.started.localeCompare(a.execution.started)),
  );
  const lines = $derived(
    withIds(
      known
        .flatMap(({ stage, page }) => (page?.lines ?? []).map((line) => ({ stage, at: new Date(line.time), message: clean(line.message) })))
        .sort((a, b) => a.at.getTime() - b.at.getTime())
        .map((line) => ({ ...line, time: line.at.toLocaleString(language), key: `${line.stage.id}|${line.at.getTime()}|${line.message}` })),
    ),
  );
  const entries = new Entries(() => lines);
  // The menus must not offer an entry that has left the list. The dialog may go on showing it.
  $effect(() => {
    const { marked, opened } = entries;
    if (marked && !opened && !lines.some((line) => line.id === marked.id)) untrack(() => entries.clear());
  });

  /** Stages whose logs were not searched to the end. There may be more errors. */
  const partly = $derived(known.filter(({ page }) => page && !page.complete && !page.missing && (page.lines?.length ?? 0) < mostLines).map((p) => p.stage.name));

  const label = $derived(isWidget ? tile.widget!.title || t("widget.untitled") : tile.resource ? tile.resource.name : t(`tile.${tile.kind as "alarms"}`));
  const note = $derived.by(() => {
    if (tile.kind === TileKind.TileAlarms) return parts.value ? t("alarms.ringing", { count: number(ringing.length), total: number(alarms.length) }) : "";
    if (tile.kind === TileKind.TileExecutions || tile.kind === TileKind.TileLogs) return t(`tile.${tile.kind as "logs"}`);
    return tile.metric ? t(`metric.${tile.metric as "ready"}`) : "";
  });
  const isNumber = $derived(tile.view === TileView.ViewNumber);
  const open = ({ stage, resource }: Part) => resource && pane.navigation.go(routeTo(stage.id, resource));
</script>

{#snippet problems()}
  {#if !views.length}<p class="muted">{t("tile.noStage")}</p>{/if}
  {#if missing.length}<p class="muted">{t("tile.signedOut", { stages: missing.join(", ") })}</p>{/if}
  {#if without.length}<p class="muted">{t("tile.missing", { stages: without.join(", ") })}</p>{/if}
  {#if partly.length}<p class="muted">{t("tile.partly", { stages: partly.join(", ") })}</p>{/if}
  {#each failed as { stage, error } (stage.id)}<p class="bad" role="alert">{stage.name}: {error}</p>{/each}
  {#if parts.loading && !parts.value}<p class="muted">{t("list.loading")}</p>{/if}
{/snippet}

{#if isNumber}
  <div class="tile">
    <span class="name muted" title={label}><Icon name={iconOf(tile)} size={13} /><span>{label}</span></span>
    <div class="numbers">
      {#each known.filter((p) => p.resource) as part (part.stage.id)}
        {const value = $derived(part.trend?.value)}
        <button type="button" onclick={() => open(part)}>
          <span class="value">
            <StageTag stage={part.stage} brief />
            {#if part.running}
              <strong class={{ warn: part.running[0] < part.running[1] }}>{#if part.running[0] < part.running[1]}<Icon name="warning" size={14} />{/if}{part.running.map(number).join(" / ")}</strong>
            {:else}
              <strong class={{ bad: value != null && isBad(tile, value) }}>{value == null ? "–" : text(value)}</strong>
            {/if}
          </span>
          {#if (part.trend?.points?.length ?? 0) > 1}<Sparkline values={part.trend!.points!.map((p) => p.value)} label={note} bad={value != null && isBad(tile, value)} />{/if}
        </button>
      {/each}
    </div>
    <small class="muted">{note}{#if costs && known.length}, {rangeText(range)}{/if}</small>
    {@render problems()}
  </div>
{:else}
  <div class="panel">
    <div class="bar">
      <Icon name={iconOf(tile)} size={14} />
      <strong title={label}>{label}</strong>
      {#each views as { stage } (stage.id)}<StageTag {stage} brief />{/each}
      <span class="muted">{note}</span>
    </div>
    {#if isWidget}
      {#if signedIn.length && tile.widget!.kind === "alarm"}
        <AlarmWidget stage={signedIn[0]} widget={tile.widget!} {round} />
      {:else if signedIn.length}
        {#key range}<MetricWidget stage={signedIn[0]} widget={tile.widget!} {range} {round} />{/key}
      {:else}
        <div class="notes">{@render problems()}</div>
      {/if}
    {:else}
      <div class="notes">{@render problems()}</div>
      {#if tile.view === TileView.ViewChart}
        {#if trends.some((p) => p.trend.points?.length)}
          <LineChart
            series={trends.map(({ stage, trend }) => ({ name: stage.name, stage: `stage-${stage.color}`, step: trend.step, points: trend.points ?? [] }))}
            start={Math.min(...trends.map((p) => p.trend.start))}
            end={Math.max(...trends.map((p) => p.trend.end))}
            label="{label}, {note}"
            bind:pointed={() => pointer.at, (at) => (pointer.at = at)}
          />
        {:else if trends.length}
          <p class="empty muted">{t("widget.noData")}</p>
        {/if}
      {:else if tile.kind === TileKind.TileAlarms}
        {#if alarms.length}
          <div class="scroll"><AlarmTable alarms={listed} /></div>
        {:else if parts.value}<p class="empty muted">{t("alarms.none")}</p>{/if}
      {:else if tile.kind === TileKind.TileExecutions}
        {#if executions.length}
          <div class="scroll">
            <table>
              <thead>
                <tr>
                  <th>Execution</th>
                  <th class="stage">Stage</th>
                  <th class="state">{t("executions.status")}</th>
                  <th class="time">{t("executions.started")}</th>
                </tr>
              </thead>
              <tbody>
                {#each executions as { stage, execution } (`${stage.id}|${execution.arn}`)}
                  <tr onclick={() => workspace.showBeside({ stageId: stage.id, view: "execution", execution: execution.arn }, pane)}>
                    <td title={execution.name}><button type="button">{shortName(execution.name)}</button></td>
                    <td><StageTag {stage} brief /></td>
                    <td><StatusLabel status={execution.status} /></td>
                    <td>{dateTime(new Date(execution.started), language)}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else if known.some((p) => p.executions)}<p class="empty muted">{t("tile.noFailures", { period: rangeText(range) })}</p>{/if}
      {:else if lines.length}
        <div class="scroll log">
          {#each lines as line (line.id)}
            {const { stage, at, message } = $derived(line)}
            {const kind = $derived(level(message) ?? "error")}
            <!-- The menu of the app offers the same for the keyboard. -->
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
            <div
              class={[kind, { current: line.id === entries.marked?.id }]}
              onclick={() => entries.mark(line)}
              onmousedown={entries.rememberSelection}
              oncontextmenu={(e) => entries.prepareMenu(e, line)}
              {@attach line.id === entries.marked?.id && follow}
            >
              <Icon name={kind === "warn" ? "warning" : "cross"} size={11} />
              <time>{dateTime(at, language, true)}</time>
              {#if views.length > 1}<StageTag {stage} brief />{/if}
              <span title={message}>{message.slice(0, 500)}</span>
            </div>
          {/each}
        </div>
      {:else if known.some((p) => p.page?.complete)}<p class="empty muted">{t("tile.noProblems", { period: rangeText(range) })}</p>{/if}
    {/if}
  </div>
{/if}
{#if entries.opened}
  <JsonDialog line={entries.opened} time={entries.opened.time} onstep={(direction) => entries.step(direction)} onclose={() => (entries.opened = undefined)} />
{/if}

<style>
  .tile,
  .panel {
    flex: 1;
    min-width: 0;
    min-height: 0;
  }
  .tile {
    padding: 8px 14px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    overflow: auto;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
  }
  .panel > .bar {
    flex-wrap: nowrap;
    overflow: hidden;
  }
  .bar > :global(.tag) {
    flex: none;
  }
  .bar > .muted {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .bar > strong {
    min-width: 40px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .name span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .numbers {
    display: flex;
    flex-wrap: wrap;
    gap: 0 18px;
  }
  .numbers button {
    flex: 1;
    padding: 0;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    border: 0;
    background: transparent;
    text-align: left;
  }
  .value {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .value strong:last-child {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--title-size);
    line-height: 1.4;
    white-space: nowrap;
  }
  .warn {
    color: var(--warn);
  }
  .bad {
    color: var(--bad);
  }
  p {
    overflow-wrap: anywhere;
  }
  .notes > p:first-child {
    padding-top: 8px;
  }
  .notes > p,
  .empty {
    padding: 0 14px 4px;
  }
  .empty {
    padding-top: 10px;
  }
  .stage {
    width: 84px;
  }
  .state {
    width: 118px;
  }
  .time {
    width: 104px;
  }
  .log {
    padding: 4px 0;
    background: var(--panel);
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.55;
    user-select: text;
    -webkit-user-select: text;
  }
  .log > div {
    padding: 0 12px;
    display: flex;
    align-items: center;
    gap: 9px;
    white-space: nowrap;
  }
  .log > .error {
    background: var(--bad-bg);
  }
  .log > .warn {
    background: var(--warn-bg);
    color: var(--text);
  }
  .log > .current {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  .log > .error :global(svg) {
    color: var(--bad);
  }
  .log > .warn :global(svg) {
    color: var(--warn);
  }
  .log time {
    color: var(--muted);
  }
  .log span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
