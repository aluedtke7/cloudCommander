import { Events } from "@wailsio/runtime";
import { Service, type View } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/signin";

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
