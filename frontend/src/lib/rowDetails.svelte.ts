import type { CancellablePromise } from "@wailsio/runtime";
import { SvelteMap } from "svelte/reactivity";
import { errorText } from "./format";

/** Each one may take several requests, and AWS allows few of them per second. */
const parallel = 3;

/** What a list shows about its rows besides their names. It is read for those the user can see, and for others on request. */
export class RowDetails<Row, Details> {
  #known = new SvelteMap<string, Details>();
  #visible = new Map<string, Row>();
  #queue: Row[] = [];
  #active = new Map<string, CancellablePromise<Details>>();
  /** Those needed even while they are out of view. They come last. */
  #required: Row[] = [];
  /** What is known about these is old. */
  #stale = new Set<string>();

  constructor(
    readonly keyOf: (row: Row) => string,
    readonly request: (row: Row) => CancellablePromise<Details>,
    /** Returns what to show after an error. */
    readonly failed: (error: string) => Details,
  ) {}

  of(row: Row): Details | undefined {
    return this.#known.get(this.keyOf(row));
  }

  show(row: Row) {
    this.#visible.set(this.keyOf(row), row);
    if (this.#isMissing(row)) this.#ask(row);
  }

  /** What scrolls out of view before its turn is not asked for, unless it is required. */
  hide(row: Row) {
    const key = this.keyOf(row);
    this.#visible.delete(key);
    this.#queue = this.#queue.filter((r) => this.keyOf(r) !== key);
  }

  /** Reads these too, for example because a filter depends on them. */
  require(rows: Row[]) {
    this.#required = rows;
    this.#next();
  }

  /** Reads those again that the user can see or that are required, and the others once they come into view. */
  refresh() {
    const required = new Set(this.#required.map(this.keyOf));
    for (const key of [...this.#known.keys()]) {
      // The list may draw its rows anew before it is their turn. Being old, they are asked for again.
      if (required.has(key) || this.#visible.has(key)) this.#stale.add(key);
      else this.#known.delete(key);
    }
    for (const row of this.#visible.values()) this.#ask(row);
    this.#next();
  }

  stop() {
    this.#queue = [];
    this.#required = [];
    this.#visible.clear();
    for (const call of this.#active.values()) call.cancel();
    this.#active.clear();
  }

  #isMissing(row: Row): boolean {
    const key = this.keyOf(row);
    return !this.#known.has(key) || this.#stale.has(key);
  }

  #ask(row: Row) {
    const key = this.keyOf(row);
    if (this.#active.has(key) || this.#queue.some((r) => this.keyOf(r) === key)) return;
    this.#queue.push(row);
    this.#next();
  }

  #next() {
    while (this.#active.size < parallel) {
      const row = this.#queue.shift() ?? this.#required.find((r) => this.#isMissing(r) && !this.#active.has(this.keyOf(r)));
      if (!row) return;
      this.#load(row);
    }
  }

  async #load(row: Row) {
    const key = this.keyOf(row);
    const call = this.request(row);
    this.#active.set(key, call);
    this.#stale.delete(key);
    let details: Details;
    try {
      details = await call;
    } catch (e) {
      details = this.failed(errorText(e));
    }
    if (this.#active.get(key) !== call) return; // stopped
    this.#active.delete(key);
    this.#known.set(key, details);
    this.#next();
  }
}
