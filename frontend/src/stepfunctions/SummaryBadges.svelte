<script lang="ts">
  import type { TaskSummary } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import TaskBadge from "../lib/TaskBadge.svelte";
  import { describe } from "./describe";

  /** Says in words how many ECS tasks and state machines an execution has started. */
  let { summary }: { summary: TaskSummary } = $props();
</script>

{#if summary.total}
  <TaskBadge label count={summary.total} approximate={summary.approximate} />
{/if}
{#if summary.executionTotal}
  <TaskBadge
    label
    kind="executions"
    count={summary.executionTotal}
    approximate={summary.executionsApproximate}
    details={summary.executions?.map(describe).join("\n")}
  />
{/if}
