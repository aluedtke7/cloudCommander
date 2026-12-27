<script lang="ts">
  import { onDestroy } from "svelte";
  import type { Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { dateTime, nameOf } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { lasted } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import { follow, neighbour, RowCursor, rowKeys } from "../lib/rowKeys.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import type { Origins } from "./origins.svelte";
  import { size, starter } from "./tasks";

  let {
    stage,
    name,
    tasks,
    selected = $bindable(),
    origins,
  }: {
    stage: Stage;
    /** The ARN of the cluster or service the tasks belong to. */
    name: string;
    tasks: Task[];
    /** The ARN of a task. */
    selected: string;
    /** Shows what started the tasks. Without it, they all belong to the same service. */
    origins?: Origins;
  } = $props();

  const cursor = new RowCursor();
  onDestroy(() => cursor.stop());
  /** The ARN of the marked task. Its logs are shown once the key rests. */
  const marked = $derived(cursor.pending || selected);

  function step(direction: 1 | -1) {
    const next = neighbour(tasks, tasks.find((task) => task.arn === marked), direction);
    if (next) cursor.moveTo(next.arn, () => (selected = next.arn));
  }

  function choose(task: Task) {
    cursor.stop();
    selected = task.arn;
  }

  const language = $derived(preferences.view.activeLanguage);
</script>

<table {@attach rowKeys(`tasks|${stage.id}|${name}`, step)}>
  <thead>
    <tr>
      <th class="id">Task</th>
      <th class="state">{t("executions.status")}</th>
      <th>{t("tasks.definition")}</th>
      {#if origins}<th>{t("tasks.startedBy")}</th>{:else}<th>{t("tasks.zone")}</th>{/if}
      {#if origins}<th class="size">{t("tasks.size")}</th>{/if}
      <th class="time">{t("executions.started")}</th>
      <th class="lasted">{t("executions.duration")}</th>
    </tr>
  </thead>
  <tbody>
    {#each tasks as task (task.arn)}
      <tr class={{ selected: task.arn === marked }} onclick={() => choose(task)} {@attach task.arn === marked && follow}>
        <td class="mono">
          <button type="button" title={task.arn} aria-pressed={task.arn === marked}>{nameOf(task.arn).slice(0, 8)}</button>
        </td>
        <td><StatusLabel status={task.state} title={task.reason} /></td>
        <td title={task.definition}>{task.definition}</td>
        {#if origins}
          {const origin = $derived(origins.of(task))}
          <td title={starter(task, origin)}>
            <span class="starter">
              {#if task.service || origin}<Icon name={origin ? "flow" : "box"} size={12} />{/if}{starter(task, origin) || "–"}
            </span>
          </td>
        {:else}
          <td>{task.zone}</td>
        {/if}
        {#if origins}<td>{size(task.cpu, task.memory, language)}</td>{/if}
        <td>{dateTime(new Date(task.created), language)}</td>
        <td>{lasted({ started: task.started, stopped: task.stopped })}</td>
      </tr>
    {/each}
  </tbody>
</table>

<style>
  .id {
    width: 84px;
  }
  .state {
    width: 134px;
  }
  .time {
    width: 112px;
  }
  .size {
    width: 128px;
  }
  .lasted {
    width: 92px;
  }
  .mono button {
    font-family: var(--mono);
    font-size: 12px;
  }
  .starter {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  tr.selected {
    background: var(--selected);
  }
</style>
