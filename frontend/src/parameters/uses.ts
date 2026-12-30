import type { Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
import type { TaskStart } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/uses";
import { grouped, type TaskGroup } from "../uses/uses";

/** Tells which versions tasks got when they were started, the latest first. Without a number, one is older than all that are known. */
export function taskGroups(tasks: TaskStart[], current: Version, versions: Version[]): TaskGroup[] {
  // Without permission for the history, only the current version is known.
  const known = (versions.length ? versions : [current]).toSorted((a, b) => b.number - a.number);
  const at = (time: string | null) => (time === null ? known[0] : known.find((v) => v.changed && new Date(v.changed) <= new Date(time)));
  return grouped(
    tasks.map(({ created, started }) => {
      const got = at(created);
      // ECS reads the value somewhere between these two points in time.
      if (got?.number !== at(started)?.number) return { state: "unclear" };
      return { state: isSame(got, current) ? "current" : "old", number: got?.number };
    }),
  );
}

/** A new version may have the old value, for example if only the description has changed. */
function isSame(version: Version | undefined, current: Version): boolean {
  if (!version) return false;
  return version.number === current.number || (version.value !== null && version.value === current.value);
}
