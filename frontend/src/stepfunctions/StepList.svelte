<script lang="ts">
  import { StepStatus, type Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { lasted } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import TaskBadge from "../lib/TaskBadge.svelte";
  import StepFilter, { filtered, type StepSelection } from "./StepFilter.svelte";
  import { total, type Listed, type Notable } from "./tasks";

  /** The steps of an execution, to choose one of them. */
  let {
    states,
    steps,
    notable,
    selected = $bindable(),
  }: { states: Listed[]; steps: Map<string, Step>; notable: Notable; selected: string } = $props();

  // The user may choose another one, even if the execution goes on.
  // svelte-ignore state_referenced_locally
  let filter = $state<StepSelection>(notable.ecs.length ? "ecs" : notable.failed.length ? "failed" : "all");
  const listed = $derived(filtered(filter, states, notable));

  function result(s: Step): string {
    if (s.status === StepStatus.StepSucceeded && s.started && s.stopped && s.runs === 1) return lasted(s);
    return t(`status.${s.status}` as "status.failed");
  }
</script>

<div class="steps">
  <div class="filters"><StepFilter {states} {notable} bind:filter /></div>
  <div class="scroll">
    {#each listed as { state: s, depth } (s.name)}
      {const step = $derived(steps.get(s.name)!)}
      {const count = $derived(total(step.counts))}
      {const subs = $derived(total(step.executionCounts))}
      <button
        type="button"
        class="step"
        style:padding-left="{10 + (filter === 'all' ? depth * 12 : 0)}px"
        aria-current={s.name === selected && "true"}
        onclick={() => (selected = s.name)}
      >
        <span>
          <strong title={s.name}>{s.name}</strong>
          <StatusLabel status={step.status} text={result(step)} />
        </span>
        {#if s.service === "ecs" || count}<TaskBadge {count} />{:else if subs}<TaskBadge kind="executions" count={subs} />{/if}
      </button>
    {:else}
      <p>{t(filter === "ecs" ? "tasks.none" : "list.noMatch")}</p>
    {/each}
  </div>
</div>

<style>
  .steps {
    width: 216px;
    flex: none;
    display: flex;
    flex-direction: column;
    border-right: 1px solid var(--line);
  }
  .filters {
    padding: 8px;
    border-bottom: 1px solid var(--line);
  }
  .step {
    width: 100%;
    padding: 6px 10px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: transparent;
    text-align: left;
  }
  .step:hover,
  .step[aria-current="true"] {
    background: var(--selected);
  }
  .step > span {
    min-width: 0;
    display: flex;
    flex-direction: column;
    font-size: 11px;
  }
  .step strong {
    overflow: hidden;
    font-size: 12px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
