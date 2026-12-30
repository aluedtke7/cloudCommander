import type { CancellablePromise } from "@wailsio/runtime";
import { Loader } from "./loader.svelte";

/** How long a secret value stays on the screen, in seconds. */
export const revealTime = 60;

/** The secret value the user looks at, in one of its versions. It hides by itself. The view creates it and closes it. */
export class Revealed<Version, Value> {
  shown = $state.raw<{ version: Version; value: Value }>();
  /** The version that is being read. */
  reading = $state<Version>();
  /** How many seconds are left until it hides. */
  left = $state(0);
  #loader = new Loader<Value>();
  #timer = 0;

  get error(): string {
    return this.#loader.error;
  }

  /** Returns the value of a version, if it is the one that is shown. */
  valueOf(version: Version): Value | undefined {
    return this.shown?.version === version ? this.shown.value : undefined;
  }

  /** Shows a value once it is there. One that need not hide stays until hide is called. */
  async show(version: Version, request: CancellablePromise<Value>, hides: (value: Value) => boolean = () => true) {
    this.hide();
    this.reading = version;
    await this.#loader.load(request);
    if (!this.#loader.isCurrent(request)) return;
    this.reading = undefined;
    const { value } = this.#loader;
    this.#loader.value = undefined;
    if (value === undefined) return;
    this.shown = { version, value };
    if (!hides(value)) return;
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
