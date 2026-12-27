export type Rect = { x: number; y: number; width: number; height: number };
type Size = Pick<Rect, "width" | "height">;

/** What the user drags: the whole window, or the edges on these sides. */
export type Grip = "move" | "n" | "e" | "s" | "w" | "ne" | "nw" | "se" | "sw";
export const edges: Grip[] = ["n", "e", "s", "w", "ne", "nw", "se", "sw"];

const smallest: Size = { width: 360, height: 220 };

const between = (low: number, value: number, high: number) => Math.max(low, Math.min(value, high));

/** Moves or resizes a window. It stays on the screen and does not get too small. */
export function change({ x, y, width, height }: Rect, grip: Grip, dx: number, dy: number, screen: Size): Rect {
  if (grip === "move") {
    return { x: between(0, x + dx, screen.width - width), y: between(0, y + dy, screen.height - height), width, height };
  }
  let [left, top, right, bottom] = [x, y, x + width, y + height];
  if (grip.includes("w")) left = between(0, left + dx, right - smallest.width);
  if (grip.includes("e")) right = between(left + smallest.width, right + dx, screen.width);
  if (grip.includes("n")) top = between(0, top + dy, bottom - smallest.height);
  if (grip.includes("s")) bottom = between(top + smallest.height, bottom + dy, screen.height);
  return { x: left, y: top, width: right - left, height: bottom - top };
}

/** Fits a window into a screen that may have become smaller. */
export function fit(rect: Rect, screen: Size): Rect {
  const width = Math.min(rect.width, screen.width);
  const height = Math.min(rect.height, screen.height);
  return { width, height, x: between(0, rect.x, screen.width - width), y: between(0, rect.y, screen.height - height) };
}

/** A window inside of the app window, whose place and size are remembered. */
export class Floating {
  /** Where the user has put it, or undefined for its usual place. */
  rect = $state.raw<Rect>();
  #dragging: AbortController | undefined;

  constructor(readonly key: string) {
    this.rect = read(key);
  }

  /** The user has pressed the mouse button on the title or an edge of the window. */
  press(start: PointerEvent, grip: Grip, window: HTMLElement) {
    if (start.button !== 0) return;
    this.stop();
    this.#dragging = new AbortController();
    const { signal } = this.#dragging;
    const { x, y, width, height } = window.getBoundingClientRect();
    const begin = { x, y, width, height };
    const drag = (e: PointerEvent) => {
      if (!e.buttons) return this.#finish(); // let go outside of the app
      const [dx, dy] = [e.clientX - start.clientX, e.clientY - start.clientY];
      if (dx || dy || this.rect) this.rect = change(begin, grip, dx, dy, { width: innerWidth, height: innerHeight });
    };
    addEventListener("pointermove", drag, { signal });
    addEventListener("pointerup", () => this.#finish(), { signal });
    addEventListener("pointercancel", () => this.#finish(), { signal });
  }

  /** Goes back to the usual place and size. */
  reset() {
    this.stop();
    this.rect = undefined;
    localStorage.removeItem(this.key);
  }

  /** Ends a drag that is still going on. */
  stop() {
    this.#dragging?.abort();
    this.#dragging = undefined;
  }

  #finish() {
    this.stop();
    if (this.rect) localStorage.setItem(this.key, JSON.stringify(this.rect));
  }
}

/** Another version of the app may have saved something else. */
function read(key: string): Rect | undefined {
  try {
    const { x, y, width, height } = JSON.parse(localStorage.getItem(key) ?? "null") ?? {};
    return [x, y, width, height].every(Number.isFinite) && width >= smallest.width && height >= smallest.height ? { x, y, width, height } : undefined;
  } catch {
    return undefined;
  }
}
