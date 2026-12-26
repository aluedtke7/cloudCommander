import type { CancellablePromise } from "@wailsio/runtime";
import { Loader } from "./loader.svelte";

/** Something that is read again and again while a view shows it. */
export class Polled<T> {
  updated = $state<Date>();
  #loader = new Loader<T>();
  #timer = 0;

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
    clearTimeout(this.#timer);
    const request = this.request();
    await this.#loader.load(request, true);
    if (!this.#loader.isCurrent(request)) return;
    if (!this.error) this.updated = new Date();
    this.#plan();
  }

  stop() {
    clearTimeout(this.#timer);
    this.#loader.cancel();
  }

  #plan() {
    this.#timer = window.setTimeout(() => (document.hidden ? this.#plan() : this.refresh()), this.pause(this.value));
  }
}
