import type { CancellablePromise } from "@wailsio/runtime";
import { Loader } from "../lib/loader.svelte";

/** How long a secret value stays on the screen, in seconds. */
export const revealTime = 60;

/** The secret value the user looks at. It hides by itself. The view creates it and closes it. */
export class Revealed {
  /** The value with the number of its version. */
  shown = $state.raw<{ number: number; value: string }>();
  /** The version that is being read. */
  reading = $state<number>();
  /** How many seconds are left until it hides. */
  left = $state(0);
  #loader = new Loader<string>();
  #timer = 0;

  get error(): string {
    return this.#loader.error;
  }

  /** Returns the value of a version, if it is the one that is shown. */
  valueOf(number: number): string | undefined {
    return this.shown?.number === number ? this.shown.value : undefined;
  }

  async show(number: number, request: CancellablePromise<string>) {
    this.hide();
    this.reading = number;
    await this.#loader.load(request);
    if (!this.#loader.isCurrent(request)) return;
    this.reading = undefined;
    const { value } = this.#loader;
    this.#loader.value = undefined;
    if (value === undefined) return;
    this.shown = { number, value };
    // The computer may sleep in between, so counting the ticks is not enough.
    const until = Date.now() + revealTime * 1000;
    this.left = revealTime;
    this.#timer = window.setInterval(() => {
      this.left = Math.ceil((until - Date.now()) / 1000);
      if (this.left <= 0) this.hide();
    }, 1000);
  }

  hide() {
    clearInterval(this.#timer);
    this.#loader.cancel();
    this.reading = undefined;
    this.shown = undefined;
  }
}
