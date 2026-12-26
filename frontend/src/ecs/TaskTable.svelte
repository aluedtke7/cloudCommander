<script lang="ts">
  import type { Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { dateTime, nameOf } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { lasted } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import type { Origins } from "./origins.svelte";
  import { size, starter } from "./tasks";

  let {
    tasks,
    selected = $bindable(),
    origins,
  }: {
    tasks: Task[];
    /** The ARN of a task. */
    selected: string;
    /** Shows what started the tasks. Without it, they all belong to the same service. */
    origins?: Origins;
  } = $props();

  const language = $derived(preferences.view.activeLanguage);
</script>

<table>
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
      <tr class={{ selected: task.arn === selected }} onclick={() => (selected = task.arn)}>
        <td class="mono">
          <button type="button" title={task.arn} aria-pressed={task.arn === selected}>{nameOf(task.arn).slice(0, 8)}</button>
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
