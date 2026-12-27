import type { Route } from "./navigation.svelte";
import { neighbour, RowCursor } from "./rowKeys.svelte";
import { workspace, type Pane } from "./workspace.svelte";

/** A list whose entries open next to it, by a click or with ↑ and ↓. The view creates it. */
export class BesideList<T> {
  #cursor = new RowCursor();
  /** The entry that was marked last. The user may have gone on from it, for example to its logs. */
  #last = "";

  constructor(
    readonly pane: Pane,
    /** What identifies the entry that is shown next to the list, or empty if none is. */
    readonly shown: () => string,
    readonly entries: () => T[],
    readonly idOf: (entry: T) => string,
    readonly routeOf: (entry: T) => Route,
  ) {
    $effect(() => {
      if (this.marked) this.#last = this.marked;
    });
  }

  /** What identifies the marked entry. It is shown once the key rests. */
  get marked(): string {
    return this.#cursor.pending || this.shown();
  }

  /** Goes to the entry above or below, as long as one is shown next to the list. */
  step = (direction: 1 | -1) => {
    if (!this.pane.follower) return;
    const current = this.marked || this.#last;
    const entries = this.entries();
    const next = neighbour(entries, entries.find((entry) => this.idOf(entry) === current), direction);
    if (next) this.#cursor.moveTo(this.idOf(next), () => this.pane.follower && workspace.showBeside(this.routeOf(next), this.pane));
  };

  choose(entry: T) {
    this.stop();
    workspace.showBeside(this.routeOf(entry), this.pane);
  }

  stop() {
    this.#cursor.stop();
  }
}
