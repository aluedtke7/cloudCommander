<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Invocation } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
  import { Service as StepFunctions, type Origin } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, milliseconds, nameOf } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number, rangeText } from "../lib/localized";
  import { rangeKey, rangeOf } from "../lib/period";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import OriginSearch from "../lib/OriginSearch.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import Sparkline from "../lib/Sparkline.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import Tile from "../lib/Tile.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { routeOfArn } from "../lib/arns";
  import { isTopicOf } from "../sns/topics";
  import { queueUrl } from "../sqs/queues";
  import LogView from "../logs/LogView.svelte";
  import AnswerPanel from "./AnswerPanel.svelte";
  import { callOf } from "./calls.svelte";
  import { filterOf } from "./filter";
  import { callersOf, functionState, runtimeName, share, triggerText } from "./functions";
  import { InvocationLines } from "./invocationLog.svelte";
  import { InvocationList, keyOf } from "./invocationList.svelte";
  import Invocations from "./Invocations.svelte";
  import InvokeDialog from "./InvokeDialog.svelte";

  const pane = usePane();
  let { stage, function: arn }: { stage: Stage; function: string } = $props();

  // The parent creates a new view for every function.
  // svelte-ignore state_referenced_locally
  const name = nameOf(arn);
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  // svelte-ignore state_referenced_locally
  const call = callOf(stage.id, name);
  /** Whether the user is asked for the event of an invocation. */
  let invoking = $state(false);
  const details = new Polled(
    () => Service.Details(stage.id, name),
    (d) => (d && ["creating", "updating"].includes(functionState(d)) ? 10_000 : 60_000),
  );
  const activity = new Polled(
    () => {
      const range = rangeOf(filter.value!);
      return Service.Activity(stage.id, name, range).then((activity) => ({ period: rangeKey(range), activity }));
    },
    () => 300_000, // AWS charges for every number
  );
  const coldStarts = new Polled(
    () => {
      const range = rangeOf(filter.value!);
      return Service.ColdStarts(stage.id, name, group!, range).then((counted) => ({ period: rangeKey(range), counted }));
    },
    () => 300_000, // it searches the whole period
  );
  const callers = new Polled(() => StepFunctions.Callers(stage.id), () => 300_000);
  let list = $state.raw<InvocationList>();
  untrack(() => {
    filter.load();
    details.refresh();
    callers.refresh();
  });
  onDestroy(() => {
    details.stop();
    activity.stop();
    coldStarts.stop();
    callers.stop();
    origins.cancel();
    list?.stop();
  });

  /** Stays the same when only other parts of the filter change. */
  const period = $derived(filter.value && rangeKey(filter.value));
  const group = $derived(details.value?.function.logGroup);
  $effect(() => {
    if (period) untrack(() => activity.refresh());
  });
  $effect(() => {
    if (!period || !group) return;
    untrack(() => {
      if (list?.group !== group) {
        list?.stop();
        list = new InvocationList(stage.id, name, group, pane);
      }
      list.reload(rangeOf(filter.value!));
      coldStarts.refresh();
    });
  });

  const language = $derived(preferences.view.activeLanguage);
  const f = $derived(details.value?.function);
  const numbers = $derived(activity.value?.period === period ? activity.value?.activity : undefined);
  const cold = $derived(coldStarts.value?.period === period ? coldStarts.value?.counted : undefined);
  const memory = $derived((list?.all ?? []).reduce((most, i) => Math.max(most, i.memoryUsed), 0));
  const time = (value: number | null | undefined) => (value == null ? "–" : milliseconds(value, language));

  const machines = $derived(callersOf({ arn, name }, callers.value?.callers ?? []));

  /** Which executions the invocations belong to, as far as the app has seen them. */
  const origins = new Loader<{ [id: string]: Origin | undefined } | null>();
  let shown = $state.raw<Invocation[]>([]);
  const requestIds = $derived(shown.map((i) => i.requestId));
  $effect(() => {
    if (!requestIds.length) return;
    const request = StepFunctions.Origins(stage.id, requestIds);
    untrack(() => origins.load(request, true));
  });

  let selected = $state("");
  const chosen = $derived(list?.all.find((i) => keyOf(i) === selected));

  function refresh() {
    details.refresh();
    if (period) activity.refresh();
    if (period && group) coldStarts.refresh();
    list?.refresh();
    callers.refresh();
  }
  const openGroup = (stream?: string) => pane.navigation.go({ stageId: stage.id, view: "logGroup", group: group!, stream });
</script>

{#snippet queueLink(url: string)}
  <button type="button" class="link" onclick={() => pane.navigation.go({ stageId: stage.id, view: "queue", queue: url })}>{nameOf(url)}</button>
{/snippet}

<div class="view">
  <ViewHeader {stage} title={name} resource={resourceOf({ stageId: stage.id, view: "function", function: arn })}>
    {#if details.value}<StatusLabel status={functionState(details.value)} title={details.value.reason} />{/if}
    {#snippet actions()}
      {#if stage.protection !== Protection.ProtectionReadOnly}
        <Button disabled={call.running} onclick={() => (invoking = true)}>{t("invoke.action")}</Button>
      {/if}
      <Button primary disabled={!group} onclick={() => openGroup()}><Icon name="lines" />Logs</Button>
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if details.value && f}
    <div class="tiles">
      <Tile label={t("function.calls")} value={numbers ? number(numbers.calls) : "–"} note={filter.value ? rangeText(filter.value) : ""} error={activity.error}>
        {#if numbers?.calls}<Sparkline values={numbers.callHistory ?? []} label={t("functions.history.note")} />{/if}
      </Tile>
      <Tile label={t("function.errors")} value={numbers ? number(numbers.errors) : "–"} note={numbers ? share(numbers.errors, numbers.calls, language) : ""} error={activity.error} bad={!!numbers?.errors}>
        {#if numbers?.errors}<Sparkline values={numbers.errorHistory ?? []} label={t("function.errors.history")} bad />{/if}
      </Tile>
      <Tile label={t("function.p95")} value={time(numbers?.p95)} note={t("function.median", { time: time(numbers?.median) })} error={activity.error}>
        {#if numbers?.p95 != null}<Sparkline values={numbers.p95History ?? []} label={t("function.p95.history")} />{/if}
      </Tile>
      <div class="wide">
        <Tile label={t("function.throttled")} value={numbers ? number(numbers.throttled) : "–"} note={numbers ? t("function.concurrent", { count: number(numbers.concurrent) }) : ""} error={activity.error} />
      </div>
    </div>
    <div class="pair">
      {#if list && filter.value}<div class="invocations"><Invocations {stage} {list} {filter} {numbers} {cold} origins={origins.value ?? {}} bind:shown bind:selected /></div>{/if}
      <div class="panel config">
        <div class="bar"><strong>{t("service.config")}</strong></div>
        <dl class="scroll">
          <dt>{t("function.runtime")}</dt>
          <dd>
            {[runtimeName(f), f.architecture].filter(Boolean).join(", ")}
            {#if f.outdated}<span class="warn"><Icon name="warning" size={12} />{t("function.outdated.note")}</span>{/if}
          </dd>
          <dt>{t("service.memory")}</dt>
          <dd title={memory ? t("functions.memory.note") : undefined}>{memory ? t("function.memory.of", { used: number(memory), total: number(f.memory) }) : `${number(f.memory)} MB`}</dd>
          <dt>Timeout</dt>
          <dd>{number(f.timeout)} s</dd>
          {#if f.handler}
            <dt>Handler</dt>
            <dd>{f.handler}</dd>
          {/if}
          <dt>{t("functions.triggers")}</dt>
          <dd title={t("functions.triggers.note")}>
            {#each machines as machine (machine)}
              <div>Step Functions: <button type="button" class="link" onclick={() => pane.navigation.go({ stageId: stage.id, view: "executions", stateMachine: machine })}>{nameOf(machine)}</button></div>
            {/each}
            {#each details.value.triggers ?? [] as trigger (trigger.service + trigger.arn)}
              {const queue = $derived(queueUrl(trigger.arn, stage))}
              {const other = $derived(routeOfArn(trigger.arn, stage))}
              <div title={trigger.arn}>{#if queue}SQS: {@render queueLink(queue)}{:else if isTopicOf(trigger.arn, stage)}SNS: <button type="button" class="link" onclick={() => pane.navigation.go({ stageId: stage.id, view: "topic", topic: trigger.arn })}>{trigger.name}</button>{:else if other?.view === "table"}DynamoDB: <button type="button" class="link" onclick={() => pane.navigation.go(other)}>{other.table}</button>{:else}{triggerText(trigger)}{/if}{#if trigger.disabled}&nbsp;<span class="muted">({t("function.trigger.disabled")})</span>{/if}</div>
            {:else}
              {details.value.triggersError || callers.error || machines.length ? "" : "–"}
            {/each}
            {#if details.value.triggersError || callers.error}<span class="muted" title={details.value.triggersError || callers.error}>{t("service.unreadable")}</span>{/if}
          </dd>
          <dt>Alias</dt>
          <dd>
            {(details.value.aliases ?? []).map((a) => `${a.name} → ${a.version}`).join(", ") || (details.value.aliasesError ? "" : "–")}
            {#if details.value.aliasesError}<span class="muted" title={details.value.aliasesError}>{t("service.unreadable")}</span>{/if}
          </dd>
          {#if details.value.deadLetter}
            <dt>{t("function.deadLetter")}</dt>
            {const queue = $derived(queueUrl(details.value.deadLetter, stage))}
            <dd title={details.value.deadLetter}>{#if queue}{@render queueLink(queue)}{:else}{nameOf(details.value.deadLetter)}{/if}</dd>
          {/if}
          <dt>{t("function.role")}</dt>
          <dd title={f.role}>{nameOf(f.role)}</dd>
          <dt>{t("service.logGroup")}</dt>
          <dd>{f.logGroup}</dd>
          {#if f.modified}
            <dt>{t("function.modified")}</dt>
            <dd>{dateTime(new Date(f.modified), language)}</dd>
          {/if}
        </dl>
      </div>
    </div>
    {#if chosen}
      {#key selected}
        <div class="panel log">
          <div class="bar">
            <strong>Log</strong>
            <code title={chosen.requestId}>{chosen.requestId.slice(0, 8)}</code>
            <StatusLabel status={`invocation.${chosen.outcome}`} />
            <OriginSearch
              stageId={stage.id}
              id={chosen.requestId}
              started={chosen.started}
              origin={origins.value?.[chosen.requestId]}
              onfound={(found) => (origins.value = { ...origins.value, [chosen!.requestId]: found })}
            />
            <span class="end"></span>
            <Button onclick={() => openGroup(chosen!.stream)}>{t("invocations.stream")}</Button>
            <Button onclick={() => (selected = "")} aria-label={t("logs.close")} title={t("logs.close")}><Icon name="cross" /></Button>
          </div>
          <LogView {stage} open={() => new InvocationLines(stage.id, group!, chosen!)} name={name} />
        </div>
      {/key}
    {:else if call.started}
      {#key call.started}
        <div class="answer"><AnswerPanel {stage} {call} onlog={() => list?.refreshIfIdle()} onretry={() => (invoking = true)} /></div>
      {/key}
    {/if}
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

{#if invoking}<InvokeDialog {stage} {call} onstarted={() => (selected = "")} onclose={() => (invoking = false)} />{/if}

<style>
  .view {
    container-type: inline-size;
  }
  .tiles {
    flex: none;
    display: flex;
    gap: 10px;
  }
  .wide {
    flex: 1;
    min-width: 0;
    display: flex;
  }
  .pair {
    flex: 1.2 1 0;
    min-height: 160px;
    display: flex;
    gap: 10px;
  }
  .invocations {
    flex: 2.4;
    min-width: 0;
    display: flex;
  }
  .config {
    min-width: 0;
  }
  .log,
  .answer {
    flex: 1 1 0;
    min-height: 180px;
  }
  .answer {
    display: flex;
  }
  .end {
    flex: 1;
  }
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  dl {
    margin: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: auto 1fr;
    align-content: start;
    gap: 5px 14px;
    user-select: text;
    -webkit-user-select: text;
  }
  dt {
    color: var(--muted);
  }
  dd {
    min-width: 0;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .link {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
    text-align: left;
  }
  .warn {
    display: flex;
    align-items: center;
    gap: 5px;
    color: var(--warn);
  }
  /* Next to the list, everything stands below each other. The invocations and their log come first. */
  @container (width < 760px) {
    .wide {
      display: none;
    }
    .pair {
      display: contents;
    }
    .invocations {
      flex: none;
      height: 260px;
      order: 1;
    }
    .log,
    .answer {
      flex: none;
      height: 320px;
      order: 1;
    }
    .answer {
      height: 520px;
    }
    .config {
      flex: none;
      order: 2;
    }
  }
</style>
