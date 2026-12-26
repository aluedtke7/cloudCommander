import type { Detail, State, Step, Task, TaskCounts } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { executionName, taskName } from "../lib/format";
import type { LogTarget } from "../lib/navigation.svelte";

/** The results of ECS tasks and started executions, the most important first. */
export const taskStates = ["failed", "running", "aborted", "succeeded", "started"] as const;

export function total(counts: TaskCounts): number {
  return taskStates.reduce((n, state) => n + counts[state], 0);
}

/** The result that says most about a step. */
export function worst(counts: TaskCounts): (typeof taskStates)[number] {
  return taskStates.find((state) => counts[state]) ?? "started";
}

export type Listed = { state: State; depth: number };
export type Notable = { ecs: Listed[]; failed: Listed[]; shown: Listed[]; first?: Listed };

/** Sorts out which steps use ECS, start state machines or have failed, and which of them to show first. */
export function notable(states: Listed[], steps: Map<string, Step>): Notable {
  const uses = ({ state }: Listed) => state.service === "ecs" || total(steps.get(state.name)!.counts) > 0;
  const delegates = ({ state }: Listed) => total(steps.get(state.name)!.executionCounts) > 0;
  const broken = ({ state }: Listed) => steps.get(state.name)!.status === "failed";
  const [ecs, failed] = [states.filter(uses), states.filter(broken)];
  // The innermost failed step is the cause.
  const cause = failed.reduce<Listed | undefined>((a, b) => (!a || b.depth > a.depth ? b : a), undefined);
  return { ecs, failed, shown: states.filter((s) => uses(s) || delegates(s) || broken(s)), first: cause ?? ecs[0] ?? states.find(delegates) };
}

/** Whether a step runs in the child executions of a distributed Map instead of the execution itself. */
export function runsInMapRun(states: Listed[], name: string): boolean {
  const index = states.findIndex((s) => s.state.name === name);
  let depth = states[index]?.depth ?? 0;
  // The states around the step come before it, each on a lower level.
  for (let i = index - 1; i >= 0 && depth > 0; i--) {
    if (states[i].depth >= depth) continue;
    if (states[i].state.distributed) return true;
    depth = states[i].depth;
  }
  return false;
}

/** The task whose logs most likely matter. */
export function mostRelevant(tasks: Task[]): Task | undefined {
  return tasks.find((t) => t.state === "failed") ?? tasks.find((t) => t.state === "running") ?? tasks.at(-1);
}

/** What to show for the logs of a task that a step of an execution has started. */
export function logTarget({ stateMachine, execution }: Detail, step: string, task: Task): LogTarget {
  return {
    path: [executionName(execution.arn), step, taskName(task.arn)],
    tasks: [{ arn: task.arn, definition: task.definition }],
    execution: execution.arn,
    stateMachine,
    ...(task.stopped && { ended: task.stopped }),
  };
}
