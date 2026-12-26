import { TaskState, type Filter, type ServiceDetail, type ServiceInfo, type Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
import type { Origin } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { executionName, nameOf } from "../lib/format";

/** What started a task, as far as it is known. */
export function starter(task: Task, origin?: Origin): string {
  if (task.service) return task.service;
  if (origin) return executionName(origin.execution);
  return task.startedBy;
}

/** What the user types to stop a task. Go checks it, see Task.confirmation. */
export function confirmationOf(task: Task): string {
  return task.service || nameOf(task.arn).slice(0, 8);
}

/** Says where a task belongs, from the outside in: its execution and step, or its cluster and service. */
export function taskPath(task: Task, origin?: Origin): string[] {
  if (origin) return [executionName(origin.execution), origin.step];
  const [cluster] = task.arn.split("/").slice(1, -1);
  return [cluster, task.service].filter(Boolean);
}

export function matches(task: Task, filter: Filter, origin?: Origin): boolean {
  if (filter.states?.length && !filter.states.includes(task.state)) return false;
  const query = filter.search.trim().toLowerCase();
  return !query || [nameOf(task.arn), task.definition, starter(task, origin)].some((s) => s.toLowerCase().includes(query));
}

/** Tasks in such a state may change soon. */
export function changing(tasks: Task[]): boolean {
  return tasks.some((t) => t.state === TaskState.TaskStarting || t.state === TaskState.TaskStopping);
}

/** Writes CPU units and MiB the way ECS sizes are usually named. */
export function size(cpu: string, memory: string, language: string): string {
  const amount = (value: string) => (Number(value) / 1024).toLocaleString(language, { maximumFractionDigits: 2 });
  return [cpu && `${amount(cpu)} vCPU`, memory && `${amount(memory)} GB`].filter(Boolean).join(" / ");
}

/** The state of a service in one word, as a key of StatusLabel. */
export function serviceState(s: ServiceInfo): "steady" | "deploying" | "deploymentFailed" | "short" | "idle" {
  if (s.rollout === "FAILED") return "deploymentFailed";
  if (s.rollout === "IN_PROGRESS") return "deploying";
  if (s.running < s.desired) return "short";
  return s.desired ? "steady" : "idle";
}

/** When all tasks have ended, or undefined if one is still there. */
export function endOf(tasks: { stopped: string | null }[]): Date | undefined {
  if (!tasks.length || tasks.some((t) => !t.stopped)) return undefined;
  return new Date(Math.max(...tasks.map((t) => new Date(t.stopped!).getTime())));
}

const family = (revision: string) => revision.split(":")[0];
const version = (revision: string) => Number(revision.split(":")[1]);

/** The revisions a service uses or has used, the current one first. */
export function deployedRevisions({ info, deployments }: Pick<ServiceDetail, "info" | "deployments">): string[] {
  return [...new Set([info.definition, ...(deployments ?? []).map((d) => d.definition).filter(Boolean)])];
}

/** Puts the revisions a service has used and those AWS lists into one list, newest first. */
export function revisionsToOffer(deployed: string[], listed: string[]): string[] {
  // The service may have used another task definition before.
  const own = (revision: string) => Number(family(revision) === family(deployed[0]));
  return [...new Set([...listed, ...deployed])].sort((a, b) => own(b) - own(a) || version(b) - version(a));
}

/**
 * Finds the revision to compare the active one with: the one before it, if
 * possible one that was deployed. After a rollback, newer ones are deployed too.
 */
export function revisionBefore(active: string, deployed: string[], offered: string[]): string | undefined {
  const older = offered.filter((r) => family(r) === family(active) && version(r) < version(active));
  return older.find((r) => deployed.includes(r)) ?? older[0] ?? offered.find((r) => r !== active);
}
