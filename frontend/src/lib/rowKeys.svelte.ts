import type { Attachment } from "svelte/attachments";

type Direction = 1 | -1;

/** How long a held key must rest before an entry is loaded. */
const rest = 150;

/** The lists on the screen, with what ↑ and ↓ do there. */
const lists = new Map<HTMLElement, { name: string; step: (direction: Direction) => void }>();
/** The list the user has turned to last. When its tab is split, another one with the same name takes its place. */
let used: { name: string; element: HTMLElement } | undefined;

function turnTo(e: Event) {
  if (!(e.target instanceof Element)) return;
  used = undefined;
  for (const [element, { name }] of lists) if (element.contains(e.target)) used = { name, element };
}

/** Whether something else needs the arrow keys. */
function taken(e: KeyboardEvent): boolean {
  if (e.defaultPrevented || e.shiftKey || e.altKey || e.ctrlKey || e.metaKey) return true;
  return (e.target instanceof Element && !!e.target.closest("input, select, textarea")) || !!document.querySelector("dialog[open]");
}

function press(e: KeyboardEvent) {
  if ((e.key !== "ArrowUp" && e.key !== "ArrowDown") || !used || taken(e)) return;
  const { name, element } = used;
  // Splitting a tab leaves the old list behind in the hidden one.
  const visible = [...lists].filter(([other, l]) => l.name === name && other.checkVisibility({ visibilityProperty: true }));
  const [, list] = visible.find(([other]) => other === element) ?? visible[0] ?? [];
  if (!list) return;
  e.preventDefault(); // or the list scrolls as well
  list.step(e.key === "ArrowDown" ? 1 : -1);
}

/** Lets ↑ and ↓ move through the rows of a list after the user has clicked into it. */
export function rowKeys(name: string, step: (direction: Direction) => void): Attachment<HTMLElement> {
  return (element) => {
    if (!lists.size) {
      window.addEventListener("pointerdown", turnTo, true);
      window.addEventListener("focusin", turnTo);
      window.addEventListener("keydown", press);
    }
    lists.set(element, { name, step });
    return () => {
      lists.delete(element);
      if (lists.size) return;
      window.removeEventListener("pointerdown", turnTo, true);
      window.removeEventListener("focusin", turnTo);
      window.removeEventListener("keydown", press);
    };
  };
}

/** Returns the entry before or after the current one. Without a current one, it begins at that end of the list. */
export function neighbour<T>(entries: T[], current: T | undefined, direction: Direction): T | undefined {
  const index = current === undefined ? -1 : entries.indexOf(current);
  if (index < 0) return direction > 0 ? entries[0] : entries.at(-1);
  return entries[index + direction];
}

/** The row the user has moved to. What it stands for is only loaded once the key rests. */
export class RowCursor {
  /** Empty if nothing is waiting. */
  pending = $state("");
  #timer = 0;

  moveTo(id: string, choose: () => void) {
    this.stop();
    this.pending = id;
    this.#timer = window.setTimeout(() => {
      this.pending = "";
      choose();
    }, rest);
  }

  stop() {
    clearTimeout(this.#timer);
    this.pending = "";
  }
}

/** Keeps the selected row in view, and the focus on it if that was in the list. */
export function follow(row: HTMLElement) {
  row.scrollIntoView({ block: "nearest" });
  const focused = document.activeElement;
  if (focused !== row && focused?.closest("tbody") === row.closest("tbody")) row.querySelector("button")?.focus({ preventScroll: true });
}
