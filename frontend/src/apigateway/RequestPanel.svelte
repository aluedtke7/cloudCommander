<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { TargetKind, type Request, type Target } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { InvocationLines } from "../lambda/invocationLog.svelte";
  import { InvocationSearch } from "../lambda/invocationSearch";
  import { routeOfArn } from "../lib/arns";
  import Button from "../lib/Button.svelte";
  import { dateTime, milliseconds } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import JsonWindow from "../lib/JsonWindow.svelte";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import LogView from "../logs/LogView.svelte";
  import { mayStillAppear } from "../stepfunctions/tasks";
  import { answeredAt, routeKey } from "./apis";
  import StatusCode from "./StatusCode.svelte";

  /** A call of an API, and the log of the function that has answered it. The parent creates a new one for every call. */
  let {
    stage,
    request,
    target,
    hasTargetId,
  }: {
    stage: Stage;
    request: Request;
    /** What the route leads to now, if known. */
    target: Target | undefined;
    /** Whether the access log tells which invocation it was. */
    hasTargetId: boolean;
  } = $props();

  const pane = usePane();
  const language = $derived(preferences.view.activeLanguage);
  const title = $derived(routeKey(request) || request.called);
  const targetRoute = $derived(target && routeOfArn(target.arn, stage));
  /** The function, if the app can read its log. */
  const functionArn = $derived(target?.kind === TargetKind.TargetLambda && targetRoute ? target.arn : "");
  // If API Gateway gives up waiting, there is no ID.
  const called = $derived(!hasTargetId || !!request.targetId || request.targetLatency !== null);
  const stopped = $derived(answeredAt(request));
  let showing = $state(false);

  // svelte-ignore state_referenced_locally
  const search = new InvocationSearch(stage.id, pane);
  const { found } = search;
  const soon = () => mayStillAppear({ state: "", started: request.started, stopped }, Date.now());
  const find = () => search.find({ function: functionArn, requestId: request.targetId, started: request.started, stopped, failed: request.status >= 500 }, soon);
  $effect(() => {
    if (functionArn && called) untrack(find);
  });
  onDestroy(() => search.stop());

  const group = $derived(found.value?.function.logGroup);
  const problem = $derived.by(() => {
    if (!called) return t("request.notCalled");
    if (!found.value) return t("list.loading");
    if (found.value.missing) return t("invocations.missing");
    if (found.value.candidates > 1) return t("request.ambiguous", { count: number(found.value.candidates) });
    return t(soon() ? "invocation.soon" : "invocation.notFound");
  });
  /** How much of the time API Gateway itself took, if both times are known. */
  const own = $derived(request.latency !== null && request.targetLatency !== null ? Math.max(0, request.latency - request.targetLatency) : undefined);
  /** API Gateway writes a dash for what it does not know, also where that is no JSON. */
  const isJson = $derived.by(() => {
    try {
      JSON.parse(request.entry);
      return true;
    } catch {
      return false;
    }
  });
  const time = (value: number) => milliseconds(value, language);
</script>

<div class="panel about">
  <div class="bar">
    <strong>{title}</strong><span class="muted">{dateTime(new Date(request.started), language, true)}</span>
    <span class="end"></span>
    <Button onclick={() => (showing = true)}>JSON</Button>
  </div>
  <dl>
    <dt>{t("request.answer")}</dt>
    <dd><StatusCode status={request.status} />{#if request.error}&nbsp;{request.error}{/if}</dd>
    {#if target?.name}
      <dt>{t("topic.target")}</dt>
      <dd>{#if targetRoute}<button type="button" class="link" onclick={() => pane.navigation.go(targetRoute)}>{target.name}</button>{:else}{target.name}{/if}</dd>
    {/if}
    {#if request.latency !== null}
      <dt>{t("executions.duration")}</dt>
      <dd>
        {time(request.latency)}{#if own !== undefined}, {t("request.time.parts", { gateway: time(own), target: time(request.targetLatency!) })}
          <span class="share" aria-hidden="true"><i class="own" style:flex-grow={own}></i><i style:flex-grow={request.targetLatency}></i></span>
        {/if}
      </dd>
    {/if}
    {#if request.called && request.called !== request.path}
      <dt>{t("request.path")}</dt>
      <dd>{request.called}</dd>
    {/if}
    {#if request.ip}
      <dt>{t("request.caller")}</dt>
      <dd>{request.ip}</dd>
    {/if}
    {#if request.requestId}
      <dt>Request-ID</dt>
      <dd>{request.requestId}</dd>
    {/if}
  </dl>
</div>
{#if functionArn}
  <div class="panel log">
    <div class="bar">
      <strong>{t("request.log")}</strong><span class="muted">{t("request.log.note")}</span>
      <span class="end"></span>
      {#if group && !found.value?.missing}
        <Button onclick={() => pane.navigation.go({ stageId: stage.id, view: "logGroup", group, stream: found.value?.invocation?.stream })}>
          {t(found.value?.invocation ? "invocations.stream" : "service.logGroup")}
        </Button>
      {/if}
    </div>
    {#if found.error}
      <Problem error={found.error} retry={find} />
    {:else if found.value?.invocation && group}
      <LogView {stage} open={() => new InvocationLines(stage.id, group, found.value!.invocation!)} name={target!.name} />
    {:else}
      <p role="status">{problem}</p>
    {/if}
  </div>
{/if}
{#if showing}
  <JsonWindow id={request.id} title={t("request.entry")} subtitle={title} text={request.entry} json={isJson ? request.entry : undefined} onclose={() => (showing = false)} />
{/if}

<style>
  .about {
    flex: none;
  }
  .log {
    flex: 1 1 0;
    min-height: 180px;
  }
  .end {
    flex: 1;
  }
  .log > p {
    padding: 14px;
    color: var(--muted);
    text-align: center;
  }
  dl {
    margin: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: auto 1fr;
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
  .share {
    height: 8px;
    margin-top: 5px;
    display: flex;
    gap: 2px;
    overflow: hidden;
    border-radius: 4px;
  }
  .share i {
    flex: 0 0 3px;
    background: var(--series-2);
  }
  .share .own {
    background: var(--series-1);
  }
  .link {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
    text-align: left;
  }
</style>
