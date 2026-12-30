/** How long AWS may still report the old state after a change. */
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

  /** Whether AWS may still report what was before the latest change. */
  get settling(): boolean {
    return Date.now() - this.#latest < settling;
  }

  /** How long to wait before looking again. It is shorter while something changes, or should have changed. */
  pause(isChanging: boolean): number {
    if (this.settling) return 5_000;
    return isChanging ? 10_000 : 60_000;
  }
}
