import type { Detail, Invocation, State, Step, Task, TaskCounts } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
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

/** The task or invocation whose logs most likely matter. */
export function mostRelevant<T extends { state: string }>(tasks: T[]): T | undefined {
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

/** Names an invocation as briefly as possible. The history does not always tell its ID. */
export function invocationName({ requestId }: Invocation, index: number): string {
  return requestId ? requestId.slice(0, 8) : `#${index + 1}`;
}

/**
 * Returns the ARN of a function that a state machine calls by its name or ARN.
 * It is empty if the function belongs to another account or region, where the
 * app cannot look.
 */
export function functionArn(name: string, execution: string): string {
  const [, partition, , region, account] = execution.split(":");
  const home = `arn:${partition}:lambda:${region}:${account}:function:`;
  if (!name) return "";
  return name.includes(":") ? (name.startsWith(home) ? name : "") : home + name;
}

/** Whether the log of an invocation may still arrive in CloudWatch. */
export function mayStillAppear({ state, stopped, started }: Pick<Invocation, "stopped" | "started"> & { state: string }, now: number): boolean {
  return state === "running" || now - new Date(stopped ?? started).getTime() < 120_000;
}
