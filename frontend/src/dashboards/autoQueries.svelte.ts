import { SvelteSet } from "svelte/reactivity";
import type { Widget } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";

const key = "query.auto";

/** The queries that run as soon as their dashboard is opened. AWS charges for each run, so the user chooses them one by one. */
class AutoQueries {
  #ids = new SvelteSet(read());

  has(id: string): boolean {
    return this.#ids.has(id);
  }

  set(id: string, auto: boolean) {
    const ids = new Set(read()); // another window may have changed them
    if (auto) ids.add(id);
    else ids.delete(id);
    localStorage.setItem(key, JSON.stringify([...ids]));
    this.reload();
  }

  /** Takes over what the user has chosen in other windows. */
  reload() {
    this.#ids.clear();
    for (const id of read()) this.#ids.add(id);
  }
}

export const autoQueries = new AutoQueries();

/** Names a query of a dashboard. One that was changed in AWS may cost more, so it is another one. */
export function queryId(stageId: string, dashboard: string, { region, query }: Pick<Widget, "region" | "query">): string {
  return JSON.stringify([stageId, dashboard, region, query]);
}

/** Another version of the app may have saved something else. */
function read(): string[] {
  try {
    const ids: unknown = JSON.parse(localStorage.getItem(key) ?? "[]");
    return Array.isArray(ids) ? ids.filter((id) => typeof id === "string") : [];
  } catch {
    return [];
  }
}
