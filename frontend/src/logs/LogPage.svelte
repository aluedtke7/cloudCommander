<script lang="ts">
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { nameOf, path } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import type { LogTarget } from "../lib/navigation.svelte";
  import { t } from "../lib/preferences.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import TaskLogs from "./TaskLogs.svelte";

  const navigation = useNavigation();
  /** The logs of tasks in the whole window. */
  let { stage, target }: { stage: Stage; target: LogTarget } = $props();

  /** Tasks may differ while a new version is deployed. */
  const definitions = $derived([...new Set(target.tasks.map((task) => task.definition.replace(/.*\//, "")))]);
  /** The full names, which the title shortens. */
  const facts = $derived([
    ...(target.execution ? [`Execution ${nameOf(target.execution)}`] : []),
    ...(target.tasks.length === 1 ? [`Task ${nameOf(target.tasks[0].arn)}`] : [t("logs.tasks", { count: String(target.tasks.length) })]),
    `${t("tasks.definition")} ${definitions.join(", ")}`,
  ]);
</script>

<div class="view">
  <ViewHeader {stage} title={path(target.path)}>
    {#snippet actions()}
      {#if target.execution}
        <Button onclick={() => navigation.go({ stageId: stage.id, view: "execution", execution: target.execution! })}>
          <Icon name="flow" />{t("preview.open")}
        </Button>
      {/if}
    {/snippet}
  </ViewHeader>
  <p>CloudWatch Logs · {facts.join(" · ")}</p>
  <div class="panel">
    <TaskLogs {stage} tasks={target.tasks} ended={target.ended ? new Date(target.ended) : undefined} stateMachine={target.stateMachine} />
  </div>
</div>

<style>
  p {
    color: var(--muted);
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
</style>
