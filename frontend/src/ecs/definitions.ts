import type { DefinitionUse } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";

/** The name of a task definition without its revision. */
export const familyOf = (definition: string): string => definition.split(":")[0];

/** What uses a task definition: a service with all revisions it uses, or tasks without a service. */
export type User = Pick<DefinitionUse, "cluster" | "service" | "name"> & { tasks: number; revisions: { definition: string; tasks: number }[] };

/** Groups the uses of a task definition by service, with the latest revision first. */
export function usersOf(family: string, uses: DefinitionUse[]): User[] {
  const users = new Map<string, User>();
  for (const { definition, cluster, service, name, tasks } of uses) {
    if (familyOf(definition) !== family) continue;
    const key = `${cluster}|${service}|${name}`;
    const user = users.get(key) ?? { cluster, service, name, tasks: 0, revisions: [] };
    user.tasks += tasks;
    user.revisions.push({ definition, tasks });
    users.set(key, user);
  }
  const revision = (definition: string) => Number(definition.split(":")[1]);
  for (const user of users.values()) user.revisions.sort((a, b) => revision(b.definition) - revision(a.definition));
  return [...users.values()];
}
