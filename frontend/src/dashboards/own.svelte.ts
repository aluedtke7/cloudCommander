import { Events } from "@wailsio/runtime";
import { Service, type Own, type Tile } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
import { SvelteMap } from "svelte/reactivity";
import { isComplete, withAdded } from "./tiles";
import { ownNames } from "../lib/ownNames.svelte";

/** A changed dashboard, and the IDs of the tiles it had when the user began. */
type Draft = { dashboard: Own; known: string[] };

/** The dashboards the user has put together, the same in all windows. */
class OwnDashboards {
  all = $state.raw<Own[]>([]);
  /** What the user is changing, by ID. It is kept while they look at something else. */
  #drafts = new SvelteMap<string, Draft>();

  async load() {
    // Subscribe first, so that no change gets lost in between.
    Events.On("dashboards:changed", ({ data }) => this.#show(data ?? []));
    this.#show((await Service.Own()) ?? []);
  }

  find(id: string): Own | undefined {
    return this.all.find((d) => d.id === id);
  }

  draftOf(id: string): Own | undefined {
    return this.#drafts.get(id)?.dashboard;
  }

  /** Begins to change a dashboard. */
  edit(dashboard: Own) {
    this.#drafts.set(dashboard.id, { dashboard, known: (dashboard.tiles ?? []).map((t) => t.id) });
  }

  change(id: string, next: Partial<Own>) {
    const draft = this.#drafts.get(id);
    if (draft) this.#drafts.set(id, { ...draft, dashboard: { ...draft.dashboard, ...next } });
  }

  discard(id: string) {
    this.#drafts.delete(id);
  }

  /** Saves what the user has changed. If that fails, the draft stays. */
  async finish(id: string) {
    const draft = this.#drafts.get(id);
    if (!draft) return;
    const tiles = withAdded((draft.dashboard.tiles ?? []).filter(isComplete), this.find(id)?.tiles ?? [], draft.known);
    await Service.SaveOwn({ ...draft.dashboard, tiles });
    this.discard(id);
  }

  /** Adds a dashboard and returns its ID. */
  async create(name: string, tiles: Tile[] = []): Promise<string> {
    const { id } = await Service.SaveOwn({ id: "", name, hours: 0, from: null, to: null, tiles });
    return id;
  }

  #show(all: Own[]) {
    this.all = all;
    ownNames.all = Object.fromEntries(all.map(({ id, name, tiles }) => [id, { name, stages: [...new Set((tiles ?? []).flatMap((t) => t.stages ?? []))] }]));
  }
}

export const ownDashboards = new OwnDashboards();
