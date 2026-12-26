import { Events } from "@wailsio/runtime";
import { Service, type View } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
import type { Route } from "./navigation.svelte";

/** The stages with their sign-in states, as Go reports them. */
class Stages {
  views = $state.raw<View[]>([]);
  /** The current time, for remaining durations. */
  now = $state(Date.now());

  async load() {
    // Subscribe first, so that no change gets lost in between.
    Events.On("stages:changed", (event) => (this.views = event.data ?? []));
    setInterval(() => (this.now = Date.now()), 30_000);
    this.views = (await Service.List()) ?? [];
  }
}

export const stages = new Stages();

/** Returns a route the window can show, as its stage may have been removed since. */
export function shownRoute(route: Route | undefined): Route | undefined {
  if (route && stages.views.some((v) => v.stage.id === route.stageId)) return route;
  const [first] = stages.views;
  return first && { stageId: first.stage.id, view: "stage" };
}
