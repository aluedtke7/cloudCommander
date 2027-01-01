import { SvelteMap } from "svelte/reactivity";
import { Kind, Service, type Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { Loader } from "./loader.svelte";

const kinds = [Kind.StateMachine, Kind.Cluster, Kind.Function, Kind.Repository, Kind.Instance, Kind.Queue, Kind.Parameter, Kind.Secret, Kind.Topic, Kind.API, Kind.Table, Kind.Database, Kind.Cache, Kind.Dashboard];

type List = { stageId: string; kind: Kind; loader: Loader<Resource[] | null> };

/** The resources that the sidebar lists below their services. */
export class SidebarResources {
  #lists = new SvelteMap<string, List>();

  /** What is known about the resources of a kind, if the sidebar lists them. */
  of(stage: Stage, kind: Kind | undefined): Loader<Resource[] | null> | undefined {
    return kind ? this.#lists.get(keyOf(stage, kind))?.loader : undefined;
  }

  /** Lists the resources of these stages only. It loads those of new stages, and of stages that lead elsewhere now. */
  show(stages: Stage[]) {
    const wanted = new Map(stages.flatMap((stage) => kinds.map((kind) => [keyOf(stage, kind), { stageId: stage.id, kind }] as const)));
    for (const [key, { loader }] of [...this.#lists]) {
      if (wanted.has(key)) continue;
      loader.cancel();
      this.#lists.delete(key);
    }
    for (const [key, place] of wanted) {
      if (this.#lists.has(key)) continue;
      const list = { ...place, loader: new Loader<Resource[] | null>() };
      this.#lists.set(key, list);
      load(list);
    }
  }

  /** Looks for new resources. The old ones stay until the answer is there. */
  refresh() {
    for (const list of this.#lists.values()) load(list);
  }
}

function load({ stageId, kind, loader }: List) {
  loader.load(Service.Resources(stageId, kind), true);
}

/** A stage may be changed to belong to another account. */
function keyOf({ id, accountId, region, login }: Stage, kind: Kind): string {
  return JSON.stringify([id, accountId, region, login, kind]);
}
