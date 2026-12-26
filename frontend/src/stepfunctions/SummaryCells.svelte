<script lang="ts">
  import TaskBadge from "../lib/TaskBadge.svelte";
  import { t } from "../lib/preferences.svelte";
  import { describe } from "./describe";
  import type { TaskState } from "./list.svelte";
  import StepChips from "./StepChips.svelte";

  /** The last three cells of a row: ECS tasks, started state machines, and the steps behind them. */
  let { tasks, chips }: { tasks: TaskState | undefined; chips: number } = $props();

  const summary = $derived(tasks?.summary);
</script>

{#snippet nothing(approximate: boolean)}
  <span class="muted">{approximate ? "?" : "–"}</span>
{/snippet}

{#if summary && (summary.total || summary.executionTotal)}
  <td>
    {#if summary.total}
      <TaskBadge count={summary.total} approximate={summary.approximate} />
    {:else}
      {@render nothing(summary.approximate)}
    {/if}
  </td>
  <td>
    {#if summary.executionTotal}
      <TaskBadge
        kind="executions"
        count={summary.executionTotal}
        approximate={summary.executionsApproximate}
        details={summary.executions?.map(describe).join("\n")}
      />
    {:else}
      {@render nothing(summary.executionsApproximate)}
    {/if}
  </td>
  <td><StepChips {summary} count={chips} /></td>
{:else if summary}
  <td class="muted" colspan="3">
    {t(summary.approximate || summary.executionsApproximate ? "tasks.unknown" : "tasks.nothing")}
  </td>
{:else if tasks?.error}
  <td class="muted" colspan="3" title={tasks.error}>{t("tasks.unreadable")}</td>
{:else}
  <td class="muted" colspan="3">…</td>
{/if}
