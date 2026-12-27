/** How long EC2 may still report the old state after a change. */
const settling = 60_000;

/** What the user has changed, so that the views look again. */
export class Changes {
  /** Counts the changes. A view that has not made them can watch it. */
  count = $state(0);
  #latest = -Infinity;

  add() {
    this.count++;
    this.#latest = Date.now();
  }

  /** How long to wait before looking again. It is shorter while something changes, or should have changed. */
  pause(isChanging: boolean): number {
    if (Date.now() - this.#latest < settling) return 5_000;
    return isChanging ? 10_000 : 60_000;
  }
}

export const changes = new Changes();
