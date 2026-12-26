export type Point = { x: number; y: number };

/** How long the pointer rests before something appears. */
export const restTime = 500;
/** How long it stays when the pointer moves away, so that the pointer can reach it. */
export const graceTime = 200;

/** Shows something for the item that the pointer rests on. */
export class Hover<T> {
  shown = $state.raw<{ item: T; at: Point }>();
  #timer: ReturnType<typeof setTimeout> | undefined;
  #last: Point | undefined;
  /** The item that shows nothing until the pointer has left it. */
  #dismissed: T | undefined;
  /** Whether the user works with what is shown, such as selecting text. The pointer may leave it then. */
  #held = false;

  /** The pointer moves over an item. */
  over(item: T, at: Point) {
    if (this.#held) return;
    // Browsers also report this when the content moves below a resting pointer.
    if (this.#last?.x === at.x && this.#last.y === at.y) return;
    this.#last = at;
    clearTimeout(this.#timer);
    if (item === this.#dismissed || item === this.shown?.item) return;
    this.#dismissed = undefined;
    this.#timer = setTimeout(() => (this.shown = { item, at }), this.shown ? graceTime : restTime);
  }

  /** The pointer has left the item or what is shown for it. */
  leave() {
    if (this.#held) return;
    this.#dismissed = undefined;
    clearTimeout(this.#timer);
    this.#timer = setTimeout(() => this.close(), graceTime);
  }

  /** The pointer has reached what is shown. */
  stay() {
    clearTimeout(this.#timer);
  }

  /** Keeps what is shown until it is released or closed. */
  hold() {
    clearTimeout(this.#timer);
    this.#held = true;
  }

  release() {
    this.#held = false;
  }

  close() {
    this.#held = false;
    clearTimeout(this.#timer);
    this.shown = undefined;
  }

  /** Closes and shows nothing for the item before the pointer comes back to it. */
  dismiss(item: T) {
    this.close();
    this.#dismissed = item;
  }
}
