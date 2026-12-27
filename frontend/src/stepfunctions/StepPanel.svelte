<script lang="ts">
  import type { Detail, State, Step, Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, nameOf } from "../lib/format";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import { lasted, number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import StepResults from "./StepResults.svelte";
  import { taskStates } from "./tasks";

  let {
    stage,
    state,
    step,
    detail,
    ondata,
    onlogs,
    oninvocation,
  }: {
    stage: Stage;
    state: State;
    step: Step;
    detail: Detail;
    ondata: () => void;
    onlogs: (task: Task) => void;
    oninvocation: (index: number) => void;
  } = $props();

  const language = $derived(preferences.view.activeLanguage);
</script>

<aside class="panel">
  <div class="bar">
    <strong title={state.name}>{state.name}</strong>
    <span class="end"></span>
    <StatusLabel status={step.status} />
  </div>
  <div class="scroll">
    <StepResults {stage} {state} {step} {detail} {onlogs} {oninvocation}>
      <dl>
        <dt>{t("step.type")}</dt>
        <dd>{state.distributed ? "Distributed Map" : state.type}</dd>
        {#if state.service}
          <dt>{t("step.integration")}</dt>
          <dd>{state.service}{state.action && `:${state.action}`}</dd>
        {/if}
        {#if state.function}
          <dt>{t("kind.function")}</dt>
          <dd title={state.function}>{nameOf(state.function)}</dd>
        {/if}
        {#if step.started}
          <dt>{t("executions.started")}</dt>
          <dd>{dateTime(new Date(step.started), language, true)}</dd>
          <dt>{t("executions.duration")}</dt>
          <dd>{lasted(step)}</dd>
        {/if}
        {#if step.runs > 1}
          <dt>{t("step.runs")}</dt>
          <dd>{number(step.runs)}</dd>
        {/if}
        {#if step.retries}
          <dt>{t("step.retries")}</dt>
          <dd>{number(step.retries)}</dd>
        {/if}
        {#each taskStates as key (key)}
          {#if step.counts[key]}
            <dt>{t("step.tasks", { state: t(`tasks.${key}` as Key) })}</dt>
            <dd>{number(step.counts[key])}</dd>
          {/if}
        {/each}
        {#each taskStates as key (key)}
          {#if step.executionCounts[key]}
            <dt>{t("step.subs", { state: t(`tasks.${key}` as Key) })}</dt>
            <dd>{number(step.executionCounts[key])}</dd>
          {/if}
        {/each}
      </dl>
      <Button onclick={ondata}><Icon name="document" />{t("data.title")}</Button>
    </StepResults>
  </div>
</aside>

<style>
  aside.panel {
    width: 300px;
    flex: none;
  }
  .bar strong {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .end {
    flex: 1;
  }
  .scroll {
    padding: 12px;
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 10px;
    user-select: text;
    -webkit-user-select: text;
  }
  dl {
    margin: 0;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 5px 14px;
  }
  dt {
    color: var(--muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
