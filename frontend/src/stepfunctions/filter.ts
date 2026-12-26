import {
  Presence,
  type Execution,
  type Filter,
  type StepTasks,
  type TaskSummary,
} from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";

const time = (e: Execution) => new Date(e.started).getTime();

/** The time a filter covers, in milliseconds. Without an end it lasts until now. */
export function period(filter: Filter, now: number): { since: number; until?: number } {
  if (!filter.from || !filter.to) return { since: now - filter.hours * 3_600_000 };
  // The user picks minutes, and the last one belongs to the period.
  return { since: new Date(filter.from).getTime(), until: new Date(filter.to).getTime() + 59_999 };
}

/** Whether an execution passes the filters for status and name. */
export function matches(e: Execution, filter: Filter): boolean {
  const search = filter.search.trim().toLowerCase();
  return (!filter.statuses?.length || filter.statuses.includes(e.status)) && e.name.toLowerCase().includes(search);
}

/** Whether the filter depends on what an execution has started. */
export function needsSummary(filter: Filter): boolean {
  return filter.tasks !== Presence.PresenceAny || filter.subs !== Presence.PresenceAny;
}

/** Whether an execution passes the filters for what it has started. */
export function matchesSummary(summary: TaskSummary, filter: Filter): boolean {
  const passes = (wanted: Presence, count: number) =>
    wanted === Presence.PresenceAny || count > 0 === (wanted === Presence.PresenceWith);
  return passes(filter.tasks, summary.total) && passes(filter.subs, summary.executionTotal);
}

/** Adds a page to a list, newest first, and drops what is older than since. */
export function merge(list: Execution[], page: Execution[], since: number): Execution[] {
  const all = new Map(list.map((e) => [e.arn, e]));
  for (const e of page) all.set(e.arn, e);
  return [...all.values()].filter((e) => time(e) >= since).sort((a, b) => time(b) - time(a));
}

/** The start of the oldest running execution: up to there, a list may change. */
export function reloadUntil(list: Execution[]): number {
  return Math.min(...list.filter((e) => e.status === "RUNNING").map(time), Infinity);
}

/** Picks the steps to show in a row. Steps with failures come first. */
export function important<T extends StepTasks>(steps: T[], count: number): T[] {
  const chosen = [...steps].sort((a, b) => Number(b.counts.failed > 0) - Number(a.counts.failed > 0)).slice(0, count);
  return steps.filter((s) => chosen.includes(s));
}
