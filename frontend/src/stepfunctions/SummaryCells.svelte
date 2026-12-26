<script lang="ts">
  import type { TaskSummary } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import TaskBadge from "../lib/TaskBadge.svelte";
  import { t } from "../lib/preferences.svelte";
  import { describe } from "./describe";
  import type { TaskState } from "./list.svelte";
  import StepChips from "./StepChips.svelte";

  /** The last three cells of a row: ECS tasks, started state machines, and the steps behind them. */
  let {
    tasks,
    chips,
    compact,
  }: {
    tasks: TaskState | undefined;
    chips: number;
    /** Puts everything into one cell. */
    compact: boolean;
  } = $props();

  const summary = $derived(tasks?.summary);
  const colspan = $derived(compact ? 1 : 3);
</script>

{#snippet nothing(approximate: boolean)}
  <span class="muted">{approximate ? "?" : "–"}</span>
{/snippet}

{#snippet started(summary: TaskSummary)}
  <TaskBadge
    kind="executions"
    count={summary.executionTotal}
    approximate={summary.executionsApproximate}
    details={summary.executions?.map(describe).join("\n")}
  />
{/snippet}

{#if compact && summary && (summary.total || summary.executionTotal)}
  <td>
    {#if summary.total}<TaskBadge count={summary.total} approximate={summary.approximate} />{/if}
    {#if summary.executionTotal}{@render started(summary)}{/if}
    <div><StepChips {summary} count={chips} /></div>
  </td>
{:else if summary && (summary.total || summary.executionTotal)}
  <td>
    {#if summary.total}
      <TaskBadge count={summary.total} approximate={summary.approximate} />
    {:else}
      {@render nothing(summary.approximate)}
    {/if}
  </td>
  <td>
    {#if summary.executionTotal}
      {@render started(summary)}
    {:else}
      {@render nothing(summary.executionsApproximate)}
    {/if}
  </td>
  <td><StepChips {summary} count={chips} /></td>
{:else if summary}
  <td class="muted" {colspan}>
    {t(summary.approximate || summary.executionsApproximate ? "tasks.unknown" : "tasks.nothing")}
  </td>
{:else if tasks?.error}
  <td class="muted" {colspan} title={tasks.error}>{t("tasks.unreadable")}</td>
{:else}
  <td class="muted" {colspan}>…</td>
{/if}

<style>
  div {
    margin-top: 3px;
  }
</style>
