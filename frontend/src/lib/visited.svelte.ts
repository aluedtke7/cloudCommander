import type { Route } from "./navigation.svelte";

const kept = 30;

/** Where the user has been in this window, latest first. */
class Visited {
  all = $state.raw<Route[]>([]);

  add(route: Route) {
    const key = JSON.stringify(route);
    this.all = [route, ...this.all.filter((r) => JSON.stringify(r) !== key)].slice(0, kept);
  }
}

export const visited = new Visited();
