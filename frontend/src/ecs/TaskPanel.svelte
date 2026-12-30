<script lang="ts">
  import { Service as Containers, type Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { nameOf, taskName } from "../lib/format";
  import ConsoleButton from "../lib/ConsoleButton.svelte";
  import Icon from "../lib/Icon.svelte";
  import OriginSearch from "../lib/OriginSearch.svelte";
  import PathLabel from "../lib/PathLabel.svelte";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import TaskLogs from "../logs/TaskLogs.svelte";
  import type { Origins } from "./origins.svelte";
  import { confirmationOf, endOf, starter, taskPath } from "./tasks";

  const navigation = useNavigation();
  /** The logs of a task, and what is known about its start and end. */
  let {
    stage,
    cluster,
    task,
    origins,
    onstop,
    onclose,
  }: {
    stage: Stage;
    /** ARN */
    cluster: string;
    task: Task;
    origins?: Origins;
    /** The task is about to end. */
    onstop: () => void;
    onclose: () => void;
  } = $props();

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

  /** Whether the user is asked about stopping the task. */
  let stopping = $state(false);
  const stoppable = $derived(task.state === "running" || task.state === "starting");

  async function stop(typed: string) {
    await Containers.StopTask(stage.id, cluster, task.arn, typed);
    onstop();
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
    {#if origin || !task.service}
      <OriginSearch stageId={stage.id} id={task.arn} started={task.created} {origin} onfound={(found) => origins?.remember(task, found)} />
    {/if}
    <span class="end"></span>
    {#if stoppable && stage.protection !== Protection.ProtectionReadOnly}
      <Button danger onclick={() => (stopping = true)}>{t("stopTask.action")}</Button>
    {/if}
    <ConsoleButton {stage} place={{ view: "task", cluster, task: task.arn }} />
    <Button onclick={openPage} aria-label={t("logs.open")} title={t("logs.open")}><Icon name="window" /></Button>
    <Button onclick={onclose} aria-label={t("logs.close")} title={t("logs.close")}><Icon name="cross" /></Button>
  </div>
  {#if task.state === "failed" && reason}<p class="reason">{reason}</p>{/if}
  <TaskLogs {stage} tasks={refs} ended={endOf([task])} />
</div>

{#if stopping}
  <ConfirmDialog
    {stage}
    title={t("stopTask.title", { name: taskName(task.arn) })}
    resource={confirmationOf(task)}
    facts={[
      { label: "Cluster", value: nameOf(cluster) },
      { label: t("tasks.definition"), value: task.definition },
      { label: t("tasks.startedBy"), value: starter(task, origin) || "–" },
    ]}
    note={t(task.service ? "stopTask.service" : "stopTask.note")}
    action={t("stopTask.action")}
    danger
    run={stop}
    onclose={() => (stopping = false)}
  />
{/if}

<style>
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  .end {
    flex: 1;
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
