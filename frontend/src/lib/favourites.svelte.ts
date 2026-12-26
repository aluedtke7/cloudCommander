import { Events } from "@wailsio/runtime";
import { Service, type Favourite, type Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";

/** The resources the user wants to have at hand, the same in all windows. */
class Favourites {
  all = $state.raw<Favourite[]>([]);

  async load() {
    // Subscribe first, so that no change gets lost in between.
    Events.On("favourites:changed", ({ data }) => (this.all = data ?? []));
    this.all = (await Service.Favourites()) ?? [];
  }

  has(stageId: string, { kind, id }: Resource): boolean {
    return this.all.some((f) => f.stageId === stageId && f.resource.kind === kind && f.resource.id === id);
  }

  toggle(stageId: string, resource: Resource): Promise<void> {
    return Service.SetFavourite({ stageId, resource }, !this.has(stageId, resource));
  }
}

export const favourites = new Favourites();
