<script lang="ts">
  import type { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service, type Detail } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, errorText, nameOf } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { lasted } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Pill from "../lib/Pill.svelte";
  import Problem from "../lib/Problem.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import EventList from "./EventList.svelte";
  import ExecutionActions from "./ExecutionActions.svelte";
  import { allStates, countStates, layout } from "./flow";
  import FlowView from "./FlowView.svelte";
  import InvocationLogs from "./InvocationLogs.svelte";
  import { forgetList } from "./list.svelte";
  import { Settling } from "./settling";
  import StepData from "./StepData.svelte";
  import StepList from "./StepList.svelte";
  import StepLogs from "./StepLogs.svelte";
  import StepPanel from "./StepPanel.svelte";
  import SummaryBadges from "./SummaryBadges.svelte";
  import { mostRelevant, notable } from "./tasks";
  import Timeline from "./Timeline.svelte";

  const pane = usePane();
  const { navigation } = pane;
  let {
    stage,
    execution: arn,
    data,
    step,
    invocation,
  }: {
    stage: Stage;
    execution: string;
    /** The step whose input and output to show instead of the flow. */
    data: string | undefined;
    /** The step to begin with. */
    step?: string;
    /** The number of its invocation whose log to show first. */
    invocation?: number;
  } = $props();

  /** From this size on, the flow joins unremarkable steps. */
  const large = 12;

  let detail = $state.raw<Detail>();
  let error = $state("");
  let loading = $state(false);
  // svelte-ignore state_referenced_locally
  let selected = $state(step ?? "");
  $effect(() => {
    if (step) selected = step;
    if (step && invocation !== undefined) logInvocation = { step, index: invocation };
  });
  let mode = $state<"graph" | "timeline" | "events">("graph");
  let open = $state.raw(new Set<string>());
  let expanded = $state(false);
  /** The ARN of the task whose logs are shown. */
  let logTask = $state("");
  /** The number of the invocation whose log is shown, or undefined for the most relevant one. */
  let logInvocation = $state.raw<{ step: string; index: number }>();
  let logsOpen = $state(true);
  /** Remembers the size of the graph, for all state machines. */
  const graphSize = "execution.graphSize";
  /** Whether the graph fits into its area as a whole. */
  let whole = $state(localStorage.getItem(graphSize) === "whole");
  $effect(() => localStorage.setItem(graphSize, whole ? "whole" : "readable"));
  let call: CancellablePromise<Detail> | undefined;
  let cancelNext = () => {};
  const settling = new Settling();
  /** Whether the user has changed the execution in this view. */
  let changed = false;

  const language = $derived(preferences.view.activeLanguage);
  const steps = $derived(new Map((detail?.steps ?? []).map((s) => [s.name, s])));
  const states = $derived(detail ? allStates(detail.flow) : []);
  const found = $derived(notable(states, steps));
  const chosen = $derived(states.find((s) => s.state.name === selected)?.state);
  const chosenTasks = $derived(steps.get(selected)?.tasks ?? []);
  const shownTask = $derived(chosenTasks.find((task) => task.arn === logTask) ?? mostRelevant(chosenTasks));
  const invocations = $derived(steps.get(selected)?.invocations ?? []);
  const shownInvocation = $derived.by(() => {
    if (logInvocation?.step === selected && invocations[logInvocation.index]) return logInvocation.index;
    return invocations.indexOf(mostRelevant(invocations)!);
  });
  const graph = $derived(
    detail && layout(detail.flow, { steps, open, group: !expanded && countStates(detail.flow) > large, selected }),
  );
  // Another one may become more relevant while the user reads.
  $effect(() => {
    if (shownTask) logTask = shownTask.arn;
    if (shownInvocation >= 0) logInvocation = { step: selected, index: shownInvocation };
  });

  async function load() {
    cancelNext();
    call?.cancel();
    loading = true;
    error = "";
    const request = Service.Execution(stage.id, arn);
    call = request;
    try {
      const answer = await request;
      if (call !== request) return;
      detail = answer;
      // Begins with what the user most likely looks for.
      selected ||= (found.first ?? states[0])?.state.name ?? "";
    } catch (e) {
      if (call !== request) return;
      const pause = settling.pauseAfter(errorText(e));
      if (pause) {
        cancelNext = pane.after(pause, load);
        return;
      }
      error = errorText(e);
    }
    loading = false;
    const pause = detail && settling.pause(detail.execution.status, changed);
    if (pause) cancelNext = pane.after(pause, load);
  }

  /** Reads the execution again after the user has changed it. */
  function follow() {
    changed = true;
    settling.begin();
    forgetList(stage.id, detail!.stateMachine);
    load();
  }
  untrack(load);

  /** Opens the input and output of a step, or returns to the flow. */
  function showData(step?: string) {
    navigation.go({ stageId: stage.id, view: "execution", execution: arn, ...(step !== undefined && { data: step }) });
  }
  onDestroy(() => {
    cancelNext();
    const request = call;
    call = undefined;
    request?.cancel();
  });

  function showInvocation(index: number) {
    logInvocation = { step: selected, index };
    logsOpen = true;
  }

  function showLogs(task: string) {
    logTask = task;
    logsOpen = true;
  }
</script>

<div class="view">
  <ViewHeader {stage} title={nameOf(detail?.stateMachine ?? arn.split(":").at(-2) ?? "")} place={{ stageId: stage.id, view: "execution", execution: arn }}>
    {#if detail}
      <StatusLabel status={detail.execution.status} />
      <SummaryBadges summary={detail.summary} />
    {/if}
    {#snippet actions()}
      {#if detail}
        <ExecutionActions {stage} {detail} onchange={follow} />
        <Button onclick={() => showData(data === undefined ? "" : undefined)}>
          {t(data === undefined ? "data.title" : "data.back")}
        </Button>
        <Button
          onclick={() => navigation.go({ stageId: stage.id, view: "executions", stateMachine: detail!.stateMachine })}
        >
          {t("execution.all")}
        </Button>
      {/if}
      <Button disabled={loading} onclick={load} aria-label={t("list.refresh")} title={t("list.refresh")}>
        <Icon name="refresh" />
      </Button>
    {/snippet}
  </ViewHeader>
  {#if error}<Problem {error} retry={load} />{/if}
  {#if detail && graph}
    <p class="facts">
      <span class="id">{detail.execution.name}</span>
      · {t("execution.started", { time: dateTime(new Date(detail.execution.started), language, true) })}
      · {t("execution.lasted", { duration: lasted(detail.execution) })}
      {#if detail.mapRun}· {t("execution.child")}{/if}
      {#if detail.execution.redrives}· {t("execution.redrives", { count: String(detail.execution.redrives) })}{/if}
    </p>
    {#if data !== undefined}
      {#key data}<StepData {stage} {detail} {states} initial={data} />{/key}
    {:else}
      <div class="columns">
        <div class="panel flow">
          <div class="bar">
            <strong>{t("flow.title")}</strong>
            <span class="muted">{t(states.length === 1 ? "flow.step" : "flow.steps", { count: String(states.length) })}</span>
            <span class="end"></span>
            {#if mode === "graph"}
              {#if countStates(detail.flow) > large}
                <Button
                  onclick={() => {
                    expanded = !expanded;
                    open = new Set();
                  }}>{t(expanded ? "flow.collapse" : "flow.expand")}</Button
                >
              {/if}
              <Button onclick={() => (whole = !whole)}>{t(whole ? "flow.readable" : "flow.fit")}</Button>
            {/if}
            <div class="modes" role="group" aria-label={t("view.choose")}>
              {#each ["graph", "timeline", "events"] as const as m (m)}
                <Pill pressed={mode === m} onclick={() => (mode = m)}>{t(`view.${m}`)}</Pill>
              {/each}
            </div>
          </div>
          {#if mode === "timeline"}
            <Timeline execution={detail.execution} {states} {steps} notable={found} bind:selected />
          {:else if mode === "events"}
            <EventList {stage} {detail} />
          {:else}
            <div class="content">
              <StepList {states} {steps} notable={found} bind:selected />
              <FlowView
                layout={graph}
                {steps}
                {selected}
                {whole}
                onselect={(name) => (selected = name)}
                onopen={(id) => (open = new Set(open).add(id))}
              />
            </div>
          {/if}
        </div>
        {#if chosen && mode !== "events"}
          {#key chosen.name}
            <StepPanel
              {stage}
              state={chosen}
              step={steps.get(chosen.name)!}
              {detail}
              ondata={() => showData(selected)}
              onlogs={(task) => showLogs(task.arn)}
              oninvocation={showInvocation}
            />
          {/key}
        {/if}
      </div>
      {#if shownTask && logsOpen && mode !== "events"}
        <div class="logs">
          <StepLogs {stage} {detail} step={steps.get(selected)!} task={shownTask} onchoose={showLogs} onclose={() => (logsOpen = false)} />
        </div>
      {:else if shownInvocation >= 0 && logsOpen && mode !== "events"}
        {#key `${selected}|${shownInvocation}`}
          <div class="logs">
            <InvocationLogs {stage} {detail} step={steps.get(selected)!} index={shownInvocation} onchoose={showInvocation} onclose={() => (logsOpen = false)} />
          </div>
        {/key}
      {/if}
    {/if}
  {:else if !error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .facts {
    color: var(--muted);
    user-select: text;
    -webkit-user-select: text;
  }
  .id {
    font-family: var(--mono);
    font-size: 0.92em;
  }
  .view {
    container-type: inline-size;
  }
  .columns {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: 12px;
  }
  .logs {
    flex: 0 0 36%;
    min-height: 170px;
    display: flex;
    flex-direction: column;
  }
  .flow {
    min-width: 0;
  }
  .end {
    flex: 1;
  }
  .modes {
    display: flex;
    gap: 5px;
  }
  .content {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  /* The flow needs the width, so the details move below it. */
  @container (max-width: 860px) {
    .columns {
      flex-direction: column;
    }
    .columns > :global(aside.panel) {
      width: auto;
      flex: 0 1 38%;
      min-height: 140px;
    }
  }
</style>
