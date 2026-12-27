import type { CancellablePromise } from "@wailsio/runtime";
import { errorText } from "./format";

/** Remembers the filters of an AWS service. */
export type FilterStore<Filter> = {
  Filter: (stageId: string) => CancellablePromise<Filter>;
  SaveFilter: (stageId: string, filter: Filter) => CancellablePromise<void>;
};

/** The filter of a stage. A list and the view next to it share it. */
export class StageFilter<Filter> {
  value = $state.raw<Filter>();
  error = $state("");
  #saving = 0;

  constructor(
    readonly stageId: string,
    readonly store: FilterStore<Filter>,
  ) {}

  async load() {
    if (this.value) return;
    const saved = await this.store.Filter(this.stageId);
    this.value ??= saved; // another view may have asked as well
  }

  change(next: Partial<Filter>) {
    this.value = { ...this.value!, ...next };
    this.error = "";
    clearTimeout(this.#saving);
    // The user may still be typing.
    this.#saving = window.setTimeout(() => {
      this.store.SaveFilter(this.stageId, this.value!).catch((e) => (this.error = errorText(e)));
    }, 300);
  }
}

/** Returns a function that always returns the same filter for a stage. */
export function stageFilters<Filter>(store: FilterStore<Filter>): (stageId: string) => StageFilter<Filter> {
  const filters = new Map<string, StageFilter<Filter>>();
  return (stageId) => {
    const filter = filters.get(stageId) ?? new StageFilter(stageId, store);
    filters.set(stageId, filter);
    return filter;
  };
}
