<script lang="ts">
  import type { Detail, Step, Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { endOf } from "../ecs/tasks";
  import Button from "../lib/Button.svelte";
  import { executionName, nameOf, taskName } from "../lib/format";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import PathLabel from "../lib/PathLabel.svelte";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import TaskLogs from "../logs/TaskLogs.svelte";
  import { logTarget } from "./tasks";

  const navigation = useNavigation();
  /** The logs of the ECS tasks a step has started, one task at a time. */
  let {
    stage,
    detail,
    step,
    task,
    onchoose,
    onclose,
  }: { stage: Stage; detail: Detail; step: Step; task: Task; onchoose: (arn: string) => void; onclose: () => void } = $props();

  const id = (arn: string) => nameOf(arn).slice(0, 8);
</script>

<div class="panel">
  <div class="bar">
    <strong>Logs</strong>
    <PathLabel parts={[executionName(detail.execution.arn), step.name]} />
    {#if step.tasks!.length > 1}
      <select class="control" aria-label="Task" value={task.arn} onchange={(e) => onchoose(e.currentTarget.value)}>
        {#each step.tasks! as other (other.arn)}
          <option value={other.arn}>{id(other.arn)} ({t(`status.${other.state}` as Key)})</option>
        {/each}
      </select>
    {:else}
      <code title={task.arn}>{taskName(task.arn)}</code>
    {/if}
    <StatusLabel status={task.state} />
    <span class="end"></span>
    <Button onclick={() => navigation.go({ stageId: stage.id, view: "logs", target: logTarget(detail, step.name, task) })} aria-label={t("logs.open")} title={t("logs.open")}>
      <Icon name="window" />
    </Button>
    <Button onclick={onclose} aria-label={t("logs.close")} title={t("logs.close")}><Icon name="cross" /></Button>
  </div>
  {#key task.arn}
    <TaskLogs {stage} tasks={[{ arn: task.arn, definition: task.definition }]} ended={endOf([task])} stateMachine={detail.stateMachine} />
  {/key}
</div>

<style>
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  .end {
    flex: 1;
  }
</style>
