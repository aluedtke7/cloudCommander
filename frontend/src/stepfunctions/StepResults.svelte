<script lang="ts">
  import type { Snippet } from "svelte";
  import type { Detail, Invocation, State, Step, Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { nameOf, shortName } from "../lib/format";
  import { lasted } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import MapRunList from "./MapRunList.svelte";
  import TaskData from "./TaskData.svelte";
  import { invocationName } from "./tasks";

  const navigation = useNavigation();
  /** What came out of a step: its error, ECS tasks, Lambda functions and executions. The children follow the error. */
  let {
    stage,
    state,
    step,
    detail,
    onlogs,
    oninvocation,
    children,
  }: {
    stage: Stage;
    state: State;
    step: Step;
    detail: Detail;
    onlogs: (task: Task) => void;
    /** Shows the log of the invocation with this index. */
    oninvocation: (index: number) => void;
    children?: Snippet;
  } = $props();

  /** A distributed Map around the step: its tasks are in other executions. */
  const outer = $derived(
    detail.steps!.find(
      (s) =>
        s.mapRun &&
        s.name !== state.name &&
        find(detail.flow.states ?? [], s.name)?.flows?.some((f) => find(f.states ?? [], state.name)),
    ),
  );
  const mapRun = $derived(step.mapRun ?? outer?.mapRun);

  function find(states: State[], name: string): State | undefined {
    for (const s of states) {
      if (s.name === name) return s;
      for (const f of s.flows ?? []) {
        const found = find(f.states ?? [], name);
        if (found) return found;
      }
    }
  }

  const tookOf = (i: Invocation) => (i.stopped ? lasted(i) : "");

  /** Explains why a task has ended, in the words of ECS. */
  function reason(task: Task): string {
    const parts = (task.containers ?? []).map((c) =>
      [c.name + (c.exitCode === null ? "" : `: ${t("task.exitCode", { code: String(c.exitCode) })}`), c.reason]
        .filter(Boolean)
        .join(", "),
    );
    return parts.join("\n") || task.reason;
  }

  /** The cause of a failed ECS task is its whole description, which the table shows. */
  const cause = $derived(step.cause.startsWith("{") && step.tasks?.length ? "" : step.cause);
  // Exit code 137 alone only says that the container was killed.
  const memory = $derived(step.tasks?.some((task) => task.containers?.some((c) => c.reason.includes("OutOfMemory"))));
</script>

{#if step.error || cause}
  <div class={["error", { caught: step.caught }]}>
    <strong>{memory ? t("task.memory") : step.error}</strong>
    {#if step.caught}<p>{t("step.caught")}</p>{/if}
    {#if cause}<pre>{cause}</pre>{/if}
  </div>
{/if}
{@render children?.()}
{#if step.tasks?.length}
  <h2>{t("filter.tasks")}</h2>
  <ul>
    {#each step.tasks as task (task.arn)}
      <li>
        <div><code title={task.arn}>{nameOf(task.arn).slice(0, 8)}</code><StatusLabel status={task.state} /><Button onclick={() => onlogs(task)}>Logs</Button></div>
        <small>{task.definition} · {task.cluster}</small>
        {#if task.state === "failed" && reason(task)}<small class="reason">{reason(task)}</small>{/if}
        {#each ["input", "output"] as const as part (part)}
          <TaskData {stage} execution={detail.execution.arn} step={step.name} {task} {part} />
        {/each}
      </li>
    {/each}
  </ul>
{/if}
{#if step.invocations?.length}
  <h2>{t("function.calls")}</h2>
  <ul>
    {#each step.invocations as invocation, index (index)}
      <li>
        <div><code title={invocation.requestId}>{invocationName(invocation, index)}</code><StatusLabel status={invocation.state} /><Button onclick={() => oninvocation(index)}>Log</Button></div>
        <small title={invocation.function}>{nameOf(invocation.function)}{#if tookOf(invocation)}&nbsp;· {tookOf(invocation)}{/if}</small>
      </li>
    {/each}
  </ul>
{/if}
{#if step.executions?.length}
  <h2>{t("step.executions")}</h2>
  {#each step.executions as arn (arn)}
    <Button
      disabled={!arn.includes(":execution:")}
      onclick={() => navigation.go({ stageId: stage.id, view: "execution", execution: arn })}
      >{arn.split(":").at(-2)} / {shortName(nameOf(arn))}</Button
    >
  {/each}
{/if}
{#if mapRun}<MapRunList {stage} {mapRun} />{/if}

<style>
  .error {
    padding: 9px 11px;
    border-radius: var(--radius);
    background: var(--bad-bg);
    overflow-wrap: anywhere;
  }
  .error strong {
    color: var(--bad);
  }
  .error.caught {
    background: var(--warn-bg);
  }
  .error.caught strong {
    color: var(--warn);
  }
  pre {
    max-height: 180px;
    margin: 4px 0 0;
    overflow: auto;
    font-family: var(--mono);
    font-size: 11px;
    white-space: pre-wrap;
  }
  h2 {
    font-size: inherit;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    padding: 6px 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    border-top: 1px solid var(--line);
  }
  li div {
    display: flex;
    align-items: center;
    gap: 8px;
    justify-content: space-between;
  }
  code {
    font-family: var(--mono);
    font-size: 11.5px;
  }
  small {
    font-size: 11px;
    color: var(--muted);
    overflow-wrap: anywhere;
  }
  .reason {
    color: var(--bad);
    white-space: pre-line;
  }
</style>
