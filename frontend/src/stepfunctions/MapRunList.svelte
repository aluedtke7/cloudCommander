<script lang="ts">
  import type { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import {
    Service,
    type Execution,
    type MapRun,
  } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { ExecutionStatus } from "../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types";
  import Button from "../lib/Button.svelte";
  import { errorText, shortName } from "../lib/format";
  import { lasted, number } from "../lib/localized";
  import Pill from "../lib/Pill.svelte";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { useNavigation } from "../lib/workspace.svelte";

  const navigation = useNavigation();
  /** The executions a distributed Map has started, by status. */
  let { stage, mapRun }: { stage: Stage; mapRun: MapRun } = $props();

  const parts = $derived([
    { status: ExecutionStatus.ExecutionStatusFailed, count: mapRun.failed, tone: "bad" },
    { status: ExecutionStatus.ExecutionStatusTimedOut, count: mapRun.timedOut, tone: "bad" },
    { status: ExecutionStatus.ExecutionStatusRunning, count: mapRun.running, tone: "run" },
    { status: ExecutionStatus.ExecutionStatusAborted, count: mapRun.aborted, tone: "idle" },
    { status: ExecutionStatus.ExecutionStatusSucceeded, count: mapRun.succeeded, tone: "ok" },
  ]);
  const present = $derived(parts.filter((p) => p.count));
  let chosen = $state<ExecutionStatus>();
  const status = $derived(chosen ?? present[0]?.status);
  let children = $state.raw<Execution[]>([]);
  let next = $state("");
  let loading = $state(false);
  let error = $state("");
  let call: CancellablePromise<unknown> | undefined;
  onDestroy(() => call?.cancel());

  const arn = $derived(mapRun.arn);
  $effect(() => {
    if (status) load(arn, status, "");
  });

  async function load(parent: string, status: ExecutionStatus, from: string) {
    call?.cancel();
    if (!from) children = [];
    loading = true;
    error = "";
    const request = Service.Executions(stage.id, parent, status, new Date(0).toISOString(), null, from);
    call = request;
    try {
      const page = await request;
      if (call !== request) return;
      children = from ? [...children, ...(page.executions ?? [])] : (page.executions ?? []);
      next = page.next;
    } catch (e) {
      if (call !== request) return;
      error = errorText(e);
    }
    loading = false;
  }
</script>

<h2>{t("mapRun.title")}</h2>
<div class="meter" aria-hidden="true">
  {#each parts as p (p.status)}{#if p.count}<span class={p.tone} style:flex-grow={p.count}></span>{/if}{/each}
  {#if mapRun.pending}<span style:flex-grow={mapRun.pending}></span>{/if}
</div>
<div class="filters">
  {#each present as p (p.status)}
    <Pill pressed={p.status === status} onclick={() => (chosen = p.status)}>
      <StatusLabel status={p.status} />
      {number(p.count)}
    </Pill>
  {/each}
  {#if mapRun.pending}<span>{t("mapRun.pending", { count: number(mapRun.pending) })}</span>{/if}
</div>
{#if error}<p class="error" role="alert">{error}</p>{/if}
<ul>
  {#each children as e (e.arn)}
    <li>
      <button
        type="button"
        title={e.name}
        onclick={() => navigation.go({ stageId: stage.id, view: "execution", execution: e.arn })}
      >
        {shortName(e.name)}
      </button>
      <span>{lasted(e)}</span>
    </li>
  {/each}
</ul>
{#if loading}
  <p role="status">{t("list.loading")}</p>
{:else if next && status}
  <Button onclick={() => load(arn, status, next)}>{t("executions.more")}</Button>
{/if}

<style>
  h2 {
    font-size: inherit;
  }
  .meter {
    height: 8px;
    flex: none;
    display: flex;
    gap: 2px;
    overflow: hidden;
    border-radius: var(--radius-control);
  }
  .meter span {
    min-width: 3px;
    background: var(--line);
  }
  .meter .ok {
    background: var(--ok);
  }
  .meter .bad {
    background: var(--bad);
  }
  .meter .run {
    background: var(--accent);
  }
  .meter .idle {
    background: var(--muted);
  }
  .filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px;
    font-size: 11px;
  }
  span,
  p {
    color: var(--muted);
  }
  .error {
    color: var(--bad);
    overflow-wrap: anywhere;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    padding: 5px 0;
    display: flex;
    justify-content: space-between;
    border-top: 1px solid var(--line);
  }
  li button {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-family: var(--mono);
    font-size: 11.5px;
  }
</style>
