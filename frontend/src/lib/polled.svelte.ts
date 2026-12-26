import type { CancellablePromise } from "@wailsio/runtime";
import { Loader } from "./loader.svelte";
import { usePane } from "./workspace.svelte";

/** Something that is read again and again while a view shows it. The view creates it. */
export class Polled<T> {
  updated = $state<Date>();
  #loader = new Loader<T>();
  #pane = usePane();
  #cancelNext = () => {};

  constructor(
    readonly request: () => CancellablePromise<T>,
    /** Returns how many milliseconds to wait after an answer. */
    readonly pause: (value: T | undefined) => number,
  ) {}

  get value(): T | undefined {
    return this.#loader.value;
  }

  get error(): string {
    return this.#loader.error;
  }

  get loading(): boolean {
    return this.#loader.loading;
  }

  async refresh() {
    this.#cancelNext();
    const request = this.request();
    await this.#loader.load(request, true);
    if (!this.#loader.isCurrent(request)) return;
    if (!this.error) this.updated = new Date();
    this.#plan();
  }

  stop() {
    this.#cancelNext();
    this.#loader.cancel();
  }

  #plan() {
    this.#cancelNext = this.#pane.after(this.pause(this.value), () => this.refresh());
  }
}
