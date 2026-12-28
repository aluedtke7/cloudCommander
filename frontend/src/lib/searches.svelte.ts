import type { Route } from "./navigation.svelte";

/** What the user has typed to filter a list. It stays when the list moves to a split tab or is shown again. */
class Search {
  text = $state("");

  /** Whether a name has the text in it. */
  matches(name: string): boolean {
    return name.toLowerCase().includes(this.text.trim().toLowerCase());
  }
}

const searches = new Map<string, Search>();

/** Returns the search of a list, which is the same one wherever the list of that stage is shown. */
export function searchOf(stageId: string, list: Route["view"]): Search {
  const key = `${list}|${stageId}`;
  const search = searches.get(key) ?? new Search();
  searches.set(key, search);
  return search;
}
