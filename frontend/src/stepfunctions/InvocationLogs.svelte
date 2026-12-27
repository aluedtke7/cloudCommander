<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import type { Detail, Invocation, Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { InvocationLines } from "../lambda/invocationLog.svelte";
  import { InvocationSearch } from "../lambda/invocationSearch";
  import Button from "../lib/Button.svelte";
  import { executionName, nameOf } from "../lib/format";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import PathLabel from "../lib/PathLabel.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import LogView from "../logs/LogView.svelte";
  import { functionArn, invocationName, mayStillAppear } from "./tasks";

  const pane = usePane();
  /** The log of a Lambda function that a step has invoked. The parent creates a new one for every invocation. */
  let {
    stage,
    detail,
    step,
    index,
    onchoose,
    onclose,
  }: { stage: Stage; detail: Detail; step: Step; index: number; onchoose: (index: number) => void; onclose: () => void } = $props();

  const invocation = $derived(step.invocations![index]);
  const arn = $derived(functionArn(invocation.function, detail.execution.arn));
  // svelte-ignore state_referenced_locally
  const search = new InvocationSearch(stage.id, pane);
  const { found } = search;

  function find(invocation: Invocation) {
    const { function: name, requestId, started, stopped, state } = invocation;
    search.find({ function: name, requestId, started, stopped, failed: state === "failed" }, () => mayStillAppear(invocation, Date.now()));
  }
  // The execution is read again while it runs, which may not change anything here.
  const version = $derived(JSON.stringify(invocation));
  $effect(() => {
    void version;
    untrack(() => found.value?.invocation || find(invocation));
  });
  onDestroy(() => search.stop());

  const group = $derived(found.value?.function.logGroup);
  const problem = $derived.by(() => {
    if (invocation.state === "running") return t("invocation.running");
    if (!found.value) return t("list.loading");
    if (found.value.missing) return t("invocations.missing");
    if (found.value.candidates > 1) return t("invocation.ambiguous", { count: number(found.value.candidates) });
    return t(mayStillAppear(invocation, Date.now()) ? "invocation.soon" : "invocation.notFound");
  });
</script>

<div class="panel">
  <div class="bar">
    <strong>Log</strong>
    <PathLabel parts={[executionName(detail.execution.arn), step.name]} />
    {#if step.invocations!.length > 1}
      <select class="control" aria-label={t("invocation.choose")} value={String(index)} onchange={(e) => onchoose(Number(e.currentTarget.value))}>
        {#each step.invocations! as other, i (i)}
          <option value={String(i)}>{invocationName(other, i)} ({t(`status.${other.state}` as Key)})</option>
        {/each}
      </select>
    {:else}
      <code title={invocation.requestId}>{invocationName(invocation, index)}</code>
    {/if}
    <StatusLabel status={invocation.state} />
    <span class="end"></span>
    {#if arn}
      <Button onclick={() => pane.navigation.go({ stageId: stage.id, view: "function", function: arn })}><Icon name="lambda" />{nameOf(invocation.function)}</Button>
    {/if}
    {#if group && !found.value?.missing}
      <Button onclick={() => pane.navigation.go({ stageId: stage.id, view: "logGroup", group, stream: found.value?.invocation?.stream })}>
        {t(found.value?.invocation ? "invocations.stream" : "service.logGroup")}
      </Button>
    {/if}
    <Button onclick={onclose} aria-label={t("logs.close")} title={t("logs.close")}><Icon name="cross" /></Button>
  </div>
  {#if found.error}
    <Problem error={found.error} retry={() => find(invocation)} />
  {:else if found.value?.invocation && group}
    <LogView {stage} open={() => new InvocationLines(stage.id, group, found.value!.invocation!)} name={nameOf(invocation.function)} />
  {:else}
    <p role="status">{problem}</p>
  {/if}
</div>

<style>
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  .end {
    flex: 1;
  }
  p {
    padding: 14px;
    color: var(--muted);
    text-align: center;
  }
</style>
