import { Service, type Filter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { errorText } from "../lib/format";

/** The filter of a stage. The list and the functions next to it share it, so that they show the same period. */
export class StageFilter {
  value = $state.raw<Filter>();
  error = $state("");
  #saving = 0;

  constructor(readonly stageId: string) {}

  async load() {
    if (this.value) return;
    const saved = await Service.Filter(this.stageId);
    this.value ??= saved; // another view may have asked as well
  }

  change(next: Partial<Filter>) {
    this.value = { ...this.value!, ...next };
    this.error = "";
    clearTimeout(this.#saving);
    // The user may still be typing.
    this.#saving = window.setTimeout(() => {
      Service.SaveFilter(this.stageId, this.value!).catch((e) => (this.error = errorText(e)));
    }, 300);
  }
}

const filters = new Map<string, StageFilter>();

export function filterOf(stageId: string): StageFilter {
  const filter = filters.get(stageId) ?? new StageFilter(stageId);
  filters.set(stageId, filter);
  return filter;
}
