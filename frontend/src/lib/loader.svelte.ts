import type { CancellablePromise } from "@wailsio/runtime";
import { errorText } from "./format";

/** Something that Go loads. A new request replaces the one before. */
export class Loader<T> {
  value = $state.raw<T>();
  error = $state("");
  loading = $state(false);
  #request: CancellablePromise<T> | undefined;

  /** Loads a value. With keep, the old one stays until the new one is there. */
  async load(request: CancellablePromise<T>, keep = false) {
    this.cancel();
    this.#request = request;
    if (!keep) this.value = undefined;
    this.error = "";
    this.loading = true;
    try {
      const value = await request;
      if (this.#request === request) this.value = value;
    } catch (e) {
      if (this.#request === request) this.error = errorText(e);
    }
    if (this.#request === request) this.loading = false;
  }

  /** Whether no other request has followed, and nobody has cancelled it. */
  isCurrent(request: CancellablePromise<T>): boolean {
    return this.#request === request;
  }

  cancel() {
    const request = this.#request;
    this.#request = undefined;
    this.loading = false;
    request?.cancel();
  }
}
