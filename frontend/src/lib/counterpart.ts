import type { CancellablePromise } from "@wailsio/runtime";
import { Kind, Service, type Match, type Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { mappedName } from "../parameters/names";

/** Looks for the same resource in another stage. The name of a parameter may contain that of its stage. */
export function counterpart(from: Stage, to: Stage, resource: Resource): CancellablePromise<Match> {
  const exact = Service.Counterpart(to.id, resource);
  const mapped = resource.kind === Kind.Parameter ? mappedName(resource.name, from, to) : undefined;
  if (!mapped) return exact;
  return exact.then((match) => (match.found ? match : Service.Counterpart(to.id, { ...resource, id: mapped, name: mapped })));
}
