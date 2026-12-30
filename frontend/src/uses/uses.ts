import type { Uses } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/uses";

/** What a task got when it was started: the current value or an old one. The number is that of its version, if it is known. */
export type Got = { state: "current" | "old" | "unclear"; number?: number };

/** Tasks that got the same. */
export type TaskGroup = Got & { count: number };

/** Counts the tasks that got the same, those with the current value first. */
export function grouped(all: Got[]): TaskGroup[] {
  const groups = new Map<string, TaskGroup>();
  for (const { state, number } of all) {
    const key = `${state}|${number}`;
    const group = groups.get(key) ?? { state, number, count: 0 };
    group.count++;
    groups.set(key, group);
  }
  const order = ["current", "unclear", "old"];
  return [...groups.values()].sort((a, b) => order.indexOf(a.state) - order.indexOf(b.state) || (b.number ?? 0) - (a.number ?? 0));
}

/** Who is affected by a change: those that get the value when a task starts, and those that read it themselves. */
export type Users = { atStart: string[]; itself: string[]; /** Whether all are known that the app can find. */ complete: boolean };

/** With deletion, it also names those that ask for a certain version. They do not get a new value, but miss the old one. */
export function usersOf(uses: Uses | undefined, deletion: boolean): Users {
  const affected = (uses?.uses ?? []).filter((use) => deletion || !use.selector);
  const names = (atStart: boolean) => [...new Set(affected.filter((use) => use.atStart === atStart).map((use) => use.name))];
  return { atStart: names(true), itself: names(false), complete: !!uses && !uses.error };
}
