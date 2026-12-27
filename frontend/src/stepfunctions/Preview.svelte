<script lang="ts">
  import type { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service, type Detail, type Execution } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { errorText, shortName } from "../lib/format";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import { allStates } from "./flow";
  import StepResults from "./StepResults.svelte";
  import SummaryBadges from "./SummaryBadges.svelte";
  import { logTarget, notable, taskStates, total } from "./tasks";

  const navigation = useNavigation();
  /** The steps of an execution that matter most, below the list. */
  let {
    stage,
    execution,
    updated,
    onopen,
    onbeside,
    onclose,
  }: {
    stage: Stage;
    execution: Execution;
    /** When the list was read last. */
    updated: Date | undefined;
    onopen: () => void;
    /** Opens it next to the list, if there is room. */
    onbeside?: () => void;
    onclose: () => void;
  } = $props();

  let detail = $state.raw<Detail>();
  let error = $state("");
  let selected = $state("");
  let call: CancellablePromise<Detail> | undefined;

  const steps = $derived(new Map((detail?.steps ?? []).map((s) => [s.name, s])));
  const states = $derived(detail ? allStates(detail.flow) : []);
  const { ecs, shown, first } = $derived(notable(states, steps));
  const chosen = $derived((shown.find((s) => s.state.name === selected) ?? first)?.state);

  // A finished execution is read once, a running one with every refresh of the list.
  const version = $derived(
    `${execution.status}|${execution.redrives}|${execution.status === "RUNNING" ? updated?.getTime() : ""}`,
  );
  $effect(() => {
    void version;
    untrack(load);
  });
  onDestroy(() => {
    const request = call;
    call = undefined;
    request?.cancel();
  });

  async function load() {
    const old = call;
    const request = Service.Execution(stage.id, execution.arn);
    call = request;
    old?.cancel();
    error = "";
    try {
      const found = await request;
      if (call === request) detail = found;
    } catch (e) {
      if (call === request) error = errorText(e);
    }
  }
</script>

<section class="panel" aria-label={t("preview.title")}>
  <div class="bar">
    <strong title={execution.name}>{shortName(execution.name)}</strong>
    <StatusLabel status={execution.status} />
    {#if detail}
      <SummaryBadges summary={detail.summary} />
      <span class="muted">{t("preview.steps", { count: number(ecs.length), total: number(states.length) })}</span>
    {/if}
    <span class="end"></span>
    <Button onclick={onopen}><Icon name="flow" />{t("preview.open")}</Button>
    <Button disabled={!onbeside} title={t("preview.beside.note")} onclick={onbeside}><Icon name="split" />{t("preview.beside")}</Button>
    <Button onclick={onclose} aria-label={t("preview.close")} title={t("preview.close")}><Icon name="cross" /></Button>
  </div>
  <div class="scroll">
    {#if error}<Problem {error} retry={load} />{/if}
    {#if detail}
      {#if shown.length}
        <div class="cards">
          {#each shown as { state } (state.name)}
            {const step = $derived(steps.get(state.name)!)}
            {const subs = $derived(total(step.executionCounts))}
            {const tasks = $derived(total(step.counts))}
            {const counts = $derived(tasks ? step.counts : step.executionCounts)}
            <button
              type="button"
              aria-pressed={state.name === chosen?.name}
              title={state.name}
              onclick={() => (selected = state.name)}
            >
              <strong>{state.name}</strong>
              <span>
                {#if tasks || subs}
                  <b><Icon name={tasks ? "box" : "flow"} size={11} />{number(tasks || subs)}×</b>
                  {#each taskStates as key (key)}
                    {#if counts[key]}
                      <StatusLabel status={key} text={number(counts[key])} title={t(`tasks.${key}` as Key)} />
                    {/if}
                  {/each}
                {:else}
                  <StatusLabel status={step.status} />
                {/if}
              </span>
            </button>
          {/each}
        </div>
      {:else}
        <p>{t("tasks.none")}</p>
      {/if}
      {#if chosen}
        {#key chosen.name}
          <div class="results">
            <StepResults
              {stage}
              state={chosen}
              step={steps.get(chosen.name)!}
              {detail}
              onlogs={(task) => navigation.go({ stageId: stage.id, view: "logs", target: logTarget(detail!, chosen.name, task) })}
              oninvocation={(invocation) => navigation.go({ stageId: stage.id, view: "execution", execution: execution.arn, step: chosen.name, invocation })}
            />
          </div>
        {/key}
      {/if}
    {:else if !error}
      <p role="status">{t("list.loading")}</p>
    {/if}
  </div>
</section>

<style>
  section.panel {
    flex: 0 1 42%;
    min-height: 150px;
  }
  .bar strong {
    min-width: 0;
    max-width: 320px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .end {
    flex: 1;
  }
  .scroll {
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .cards {
    flex: none;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 6px;
  }
  .cards button {
    min-width: 0;
    padding: 7px 10px;
    display: flex;
    flex-direction: column;
    gap: 3px;
    border: 1px solid var(--line);
    border-radius: var(--radius);
    background: var(--bg);
    text-align: left;
  }
  .cards button[aria-pressed="true"] {
    border-color: var(--accent);
    background: var(--selected);
  }
  .cards strong {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .cards span {
    display: flex;
    gap: 8px;
    font-size: 11px;
  }
  .cards b {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .results {
    max-width: 760px;
    display: flex;
    flex-direction: column;
    gap: 10px;
    user-select: text;
    -webkit-user-select: text;
  }
</style>
