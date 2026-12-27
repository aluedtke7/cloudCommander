import { Service, type Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
import { stageFilters } from "../lib/stageFilter.svelte";
import type { Tab } from "../lib/workspace.svelte";

/** The periods the user can choose, in hours. Go knows the same. */
export const hours = [1, 3, 12, 24, 7 * 24];

/** The period of the dashboards of a stage. */
export const rangeOf = stageFilters<Range>({ Filter: Service.Range, SaveFilter: Service.SaveRange });

/** The dashboards in a tab, which show the same time to be compared. */
export function stagesWithDashboard(tab: Tab): string[] {
  return tab.panes.flatMap(({ navigation: { current } }) => (current?.view === "dashboard" ? [current.stageId] : []));
}

/** Loads the period of a dashboard. Next to others, it takes over that of the first one, so that both can be compared. */
export async function loadRange(tab: Tab, stageId: string) {
  const own = rangeOf(stageId);
  const [first] = stagesWithDashboard(tab);
  await Promise.all([own.load(), first && rangeOf(first).load()]);
  const { value } = rangeOf(first ?? stageId);
  if (value && JSON.stringify(value) !== JSON.stringify(own.value)) own.change(value);
}

/** Changes the period of all dashboards in a tab. */
export function changeRange(tab: Tab, range: Partial<Range>) {
  for (const stageId of new Set(stagesWithDashboard(tab))) {
    const shown = rangeOf(stageId);
    if (shown.value) shown.change(range);
  }
}

/** The time under the pointer, which all charts of a tab mark. */
class Pointer {
  at = $state<number>();
}

const pointers = new WeakMap<Tab, Pointer>();

export function pointerOf(tab: Tab): Pointer {
  let pointer = pointers.get(tab);
  if (!pointer) pointers.set(tab, (pointer = new Pointer()));
  return pointer;
}
