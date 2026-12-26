<script lang="ts">
  import { StepStatus, type Execution, type Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { dateTime, duration } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { lasted, number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import { stages } from "../lib/stages.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import TaskBadge from "../lib/TaskBadge.svelte";
  import StepFilter, { filtered, type StepSelection } from "./StepFilter.svelte";
  import { total, type Listed, type Notable } from "./tasks";
  import { foldShort, longest, span, ticks } from "./timeline";

  /** Shows when the steps ran and how long they took. */
  let {
    execution,
    states,
    steps,
    notable,
    selected = $bindable(),
  }: { execution: Execution; states: Listed[]; steps: Map<string, Step>; notable: Notable; selected: string } = $props();

  let filter = $state<StepSelection>("all");
  let open = $state.raw(new Set<string>());

  const language = $derived(preferences.view.activeLanguage);
  const start = $derived(new Date(execution.started).getTime());
  /** When the steps were read. The shared clock may be older than that. */
  const read = $derived.by(() => {
    void steps;
    return Date.now();
  });
  const end = $derived(execution.stopped ? new Date(execution.stopped).getTime() : Math.max(stages.now, read));
  const length = $derived(Math.max(1, end - start));
  const listed = $derived(filtered(filter, states, notable));
  const rows = $derived(
    filter === "all"
      ? foldShort(states, { steps, length, selected, open })
      : listed.map((s) => ({ id: s.state.name, members: [s] })),
  );
  const slowest = $derived(longest(states, steps, start, end));

  const share = (time: number) => Math.min(100, (time / length) * 100);

  function bar(step: Step): string | undefined {
    const s = span(step, start, end);
    return s && `left: min(${share(s.from)}%, 100% - 4px); width: ${share(s.to) - share(s.from)}%`;
  }

  function result(step: Step): string {
    if (!step.started) return t(step.status === StepStatus.StepWaiting ? "status.waiting" : "timeline.children");
    return step.runs > 1 ? t("timeline.runs", { duration: lasted(step), count: number(step.runs) }) : lasted(step);
  }

  function details(step: Step): string {
    const status = t(`status.${step.status}` as "status.failed");
    if (!step.started) return `${step.name}: ${status}`;
    return `${step.name}: ${status}, ${dateTime(new Date(step.started), language, true)}, ${lasted(step)}`;
  }
</script>

{#snippet grid()}
  {#each ticks(length) as tick (tick.at)}<i class="tick" style:left="{share(tick.at)}%"></i>{/each}
{/snippet}

<div class="summary">
  <StepFilter {states} {notable} bind:filter />
  {#if slowest}
    <span class="muted">
      {t("timeline.longest", { step: slowest.name, percent: number(Math.round(share(slowest.time))) })}
    </span>
  {/if}
</div>
<div class="scroll">
  <div class="row axis" aria-hidden="true">
    <span>{t("timeline.step")}</span>
    <span class="time">
      {#each ticks(length) as tick (tick.at)}
        <small class={{ first: !tick.at }} style:left="{share(tick.at)}%">{tick.label}</small>
      {/each}
    </span>
    <span>{t("executions.duration")}</span>
  </div>
  {#each rows as { id, members } (id)}
    {const step = $derived(steps.get(id)!)}
    {const depth = $derived(filter === "all" ? members[0].depth : 0)}
    {#if members.length > 1}
      <button
        type="button"
        class="row folded"
        title={members.map((m) => m.state.name).join("\n")}
        onclick={() => (open = new Set(open).add(id))}
      >
        <span style:padding-left="{12 + depth * 16}px">
          <Icon name="down" size={12} />
          {t(step.status === StepStatus.StepWaiting ? "timeline.waiting" : "timeline.short", { count: number(members.length) })}
        </span>
        <span class="time">
          {@render grid()}
          {#each members as m (m.state.name)}
            {const position = $derived(bar(steps.get(m.state.name)!))}
            {#if position}<i class={["bar", steps.get(m.state.name)!.status]} style={position}></i>{/if}
          {/each}
        </span>
        <span></span>
      </button>
    {:else}
      {const position = $derived(bar(step))}
      {const tasks = $derived(total(step.counts))}
      {const subs = $derived(total(step.executionCounts))}
      <button
        type="button"
        class="row"
        aria-current={id === selected && "true"}
        title={details(step)}
        onclick={() => (selected = id)}
      >
        <span style:padding-left="{12 + depth * 16}px">
          <StatusLabel status={step.status} text="" />
          <strong>{id}</strong>
          {#if tasks}<TaskBadge count={tasks} />{:else if subs}<TaskBadge kind="executions" count={subs} />{/if}
        </span>
        <span class="time">
          {@render grid()}
          {#if position}<i class={["bar", step.status]} style={position}></i>{/if}
        </span>
        <span class={{ muted: !step.started }}>{result(step)}</span>
      </button>
    {/if}
  {:else}
    <p>{t(filter === "ecs" ? "tasks.none" : "list.noMatch")}</p>
  {/each}
</div>

<style>
  .summary {
    flex: none;
    padding: 7px 10px;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 6px 12px;
    border-bottom: 1px solid var(--line);
  }
  .row {
    width: 100%;
    height: 31px;
    box-sizing: border-box;
    padding: 0;
    display: grid;
    grid-template-columns: minmax(150px, 250px) minmax(120px, 1fr) minmax(110px, 170px);
    border: 0;
    border-bottom: 1px solid var(--line);
    background: transparent;
    text-align: left;
    white-space: nowrap;
  }
  button.row:hover,
  .row[aria-current="true"] {
    background: var(--selected);
  }
  .row > span {
    min-width: 0;
    padding: 0 12px;
    display: flex;
    align-items: center;
    gap: 7px;
    overflow: hidden;
  }
  .row strong {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .folded {
    color: var(--muted);
  }
  .axis {
    position: sticky;
    z-index: 1;
    top: 0;
    height: 26px;
    background: var(--panel);
    color: var(--muted);
    font-size: 11px;
  }
  .row > .time {
    position: relative;
    margin-right: 14px; /* shows that the bars end here, not at the next column */
    padding: 0;
  }
  .row > .time + span {
    border-left: 1px solid var(--hint); /* stands out from the marks of the time */
  }
  /* The last label may reach into the gap before the next column. */
  .axis > .time {
    overflow: visible;
  }
  .time small {
    position: absolute;
    transform: translateX(-50%);
  }
  .time .first {
    transform: none;
  }
  .tick {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 1px;
    background: var(--line);
  }
  .bar {
    position: absolute;
    top: 10px;
    height: 11px;
    min-width: 4px;
    border-radius: min(var(--radius-control), 4px);
    background: var(--muted);
  }
  .bar.succeeded {
    background: var(--ok);
  }
  .bar.failed {
    background: var(--bad);
  }
  .bar.running {
    background: var(--accent);
  }
</style>
