import type { Details } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
import type { TaskStart } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/uses";
import { grouped, type TaskGroup } from "../uses/uses";

const time = (date: string | null | undefined): number | undefined => (date ? new Date(date).getTime() : undefined);

/** Tells whether tasks got the current value of a secret when they were started. */
export function taskGroups(tasks: TaskStart[], details: Details): TaskGroup[] {
  const { from, to } = lastChange(details);
  return grouped(
    tasks.map(({ created, started }) => {
      // ECS reads the value somewhere between these two points in time.
      if (time(created)! >= to) return { state: "current" };
      return { state: started && time(started)! <= from ? "old" : "unclear" };
    }),
  );
}

/** Between which points in time the current value has replaced the one before. AWS does not name the moment. */
function lastChange({ secret, versions }: Details): { from: number; to: number } {
  const created = (label: string) => time(versions?.find((v) => v.stages?.includes(label))?.created);
  const current = created("AWSCURRENT");
  const previous = created("AWSPREVIOUS");
  const rotated = time(secret.rotation.last);
  // An older version may have been brought back, or the dates are unknown. Then nothing is certainly old.
  const from = current !== undefined && (previous === undefined || previous <= current) ? current : -Infinity;
  // A rotation makes its version the current one when it ends. Otherwise somebody may have done so at any time until the last change.
  const to = current !== undefined && from === current && rotated !== undefined && rotated >= current ? rotated : time(secret.changed);
  return { from, to: Math.max(from, to ?? Infinity) };
}
