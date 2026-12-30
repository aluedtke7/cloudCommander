import type { TaskStart, Uses, Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";

/** Tasks that got the same version. Without a number, it is older than all that are known. */
export type TaskGroup = { state: "current" | "old" | "unclear"; number?: number; count: number };

/** Tells which versions tasks got when they were started, the latest first. */
export function taskGroups(tasks: TaskStart[], current: Version, versions: Version[]): TaskGroup[] {
  // Without permission for the history, only the current version is known.
  const known = (versions.length ? versions : [current]).toSorted((a, b) => b.number - a.number);
  const at = (time: string | null) => (time === null ? known[0] : known.find((v) => v.changed && new Date(v.changed) <= new Date(time)));
  const groups = new Map<string, TaskGroup>();
  for (const { created, started } of tasks) {
    const got = at(created);
    // ECS reads the value somewhere between these two points in time.
    const clear = got?.number === at(started)?.number;
    const state = !clear ? "unclear" : isSame(got, current) ? "current" : "old";
    const key = `${state}|${clear ? got?.number : ""}`;
    const group = groups.get(key) ?? { state, number: clear ? got?.number : undefined, count: 0 };
    group.count++;
    groups.set(key, group);
  }
  const order = ["current", "unclear", "old"];
  return [...groups.values()].sort((a, b) => order.indexOf(a.state) - order.indexOf(b.state) || (b.number ?? 0) - (a.number ?? 0));
}

/** A new version may have the old value, for example if only the description has changed. */
function isSame(version: Version | undefined, current: Version): boolean {
  if (!version) return false;
  return version.number === current.number || (version.value !== null && version.value === current.value);
}

/** Who is affected by a change: those that get the value when a task starts, and those that read it themselves. */
export type Users = { atStart: string[]; itself: string[]; /** Whether all are known that the app can find. */ complete: boolean };

/** With deletion, it also names those that ask for a certain version. They do not get a new value, but miss the old one. */
export function usersOf(uses: Uses | undefined, deletion: boolean): Users {
  const affected = (uses?.uses ?? []).filter((use) => deletion || !use.selector);
  const names = (atStart: boolean) => [...new Set(affected.filter((use) => use.atStart === atStart).map((use) => use.name))];
  return { atStart: names(true), itself: names(false), complete: !!uses && !uses.error };
}
