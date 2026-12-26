<script lang="ts">
  import { onDestroy } from "svelte";
  import type { Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { Service, type OriginSearch } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { taskName } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { navigation } from "../lib/navigation.svelte";
  import PathLabel from "../lib/PathLabel.svelte";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import LogView from "../logs/LogView.svelte";
  import type { Origins } from "./origins.svelte";
  import { endOf, taskPath } from "./tasks";

  /** The logs of a task, and what is known about its start and end. */
  let {
    stage,
    task,
    origins,
    onclose,
  }: { stage: Stage; task: Task; origins?: Origins; onclose: () => void } = $props();

  const search = new Loader<OriginSearch>();
  onDestroy(() => search.cancel());

  const origin = $derived(origins?.of(task));
  const where = $derived(taskPath(task, origin));
  const refs = $derived([{ arn: task.arn, definition: task.definition }]);
  /** Why the task ended, in the words of ECS. */
  const reason = $derived(
    [
      task.reason,
      ...(task.containers ?? [])
        .filter((c) => c.reason || c.exitCode)
        .map((c) => [c.name, c.exitCode === null ? "" : t("task.exitCode", { code: String(c.exitCode) }), c.reason].filter(Boolean).join(", ")),
    ]
      .filter(Boolean)
      .join(" · "),
  );

  async function findOrigin() {
    await search.load(Service.FindOrigin(stage.id, task.arn, task.created));
    if (search.value?.origin.execution) origins?.remember(task, search.value.origin);
  }

  function openPage() {
    const ended = endOf([task])?.toISOString();
    navigation.go({ stageId: stage.id, view: "logs", target: { path: [...where, taskName(task.arn)], tasks: refs, ended, execution: origin?.execution } });
  }
</script>

<div class="panel">
  <div class="bar">
    <strong>Logs</strong>
    {#if where.length}<PathLabel parts={where} />{/if}
    <code title={task.arn}>{taskName(task.arn)}</code>
    <StatusLabel status={task.state} />
    {#if origin}
      <Button onclick={() => navigation.go({ stageId: stage.id, view: "execution", execution: origin.execution })}>
        <Icon name="flow" />{t("preview.open")}
      </Button>
    {:else if !task.service}
      {#if search.loading}
        <span class="muted" role="status">{t("tasks.searching")}</span>
        <Button onclick={() => search.cancel()}>{t("button.cancel")}</Button>
      {:else if search.value}
        <span class="muted">{t(search.value.complete ? "tasks.noOrigin" : "tasks.noOriginYet")}</span>
      {:else}
        <Button onclick={findOrigin}>{t("tasks.findOrigin")}</Button>
      {/if}
      {#if search.error}<span class="bad" role="alert">{search.error}</span>{/if}
    {/if}
    <span class="end"></span>
    <Button onclick={openPage} aria-label={t("logs.open")} title={t("logs.open")}><Icon name="window" /></Button>
    <Button onclick={onclose} aria-label={t("logs.close")} title={t("logs.close")}><Icon name="cross" /></Button>
  </div>
  {#if task.state === "failed" && reason}<p class="reason">{reason}</p>{/if}
  <LogView {stage} tasks={refs} ended={endOf([task])} />
</div>

<style>
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  .end {
    flex: 1;
  }
  .bad {
    color: var(--bad);
  }
  .reason {
    flex: none;
    padding: 7px 12px;
    background: var(--bad-bg);
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
</style>
