import { findJson } from "../logs/entryJson";
import { EntryMenu } from "../logs/entryMenu";
import { useEntryMenu, type LogCommand } from "../logs/menu.svelte";
import { neighbour } from "../lib/rowKeys.svelte";

/** An entry of a log on a dashboard, with its time as the list shows it. */
export type Entry = { id: string; time: string; message: string };

/** The log entries of a widget or tile: which one is marked, and which one the user reads as JSON. */
export class Entries {
  marked = $state.raw<Entry>();
  opened = $state.raw<Entry>();
  #menu = new EntryMenu();
  #app = useEntryMenu(
    (command) => this.#run(command),
    () => this.clear(),
  );

  constructor(readonly all: () => Entry[]) {}

  mark(entry: Entry) {
    this.marked = entry;
    this.#app.mark(!!findJson(entry.message));
  }

  /** What the rows of the list need for the mouse. */
  readonly rememberSelection = (e: MouseEvent & { currentTarget: HTMLElement }) => this.#menu.rememberSelection(e);

  prepareMenu(e: MouseEvent & { currentTarget: HTMLElement }, entry: Entry) {
    this.mark(entry);
    this.#menu.prepare(e, entry.message);
  }

  /** Goes on to the previous or next entry in the dialog. */
  step(direction: 1 | -1) {
    const all = this.all();
    const current = all.find((e) => e.id === this.opened?.id);
    // The entry may have left at the top, and everything before it.
    if (!current && direction < 0) return;
    const next = neighbour(all, current, direction);
    if (!next) return;
    this.mark(next);
    this.opened = next;
  }

  clear() {
    this.marked = undefined;
    this.opened = undefined;
    this.#app.unmark();
  }

  leave() {
    this.#app.leave();
  }

  #run(command: LogCommand) {
    if (command === "copy") this.#menu.copy(this.marked?.message);
    else if (command === "json" && this.marked && findJson(this.marked.message)) this.opened = this.marked;
  }
}

/** Gives entries IDs that stay the same when the list is read again. Entries may be the same in all they have. */
export function withIds<T extends { key: string }>(entries: T[]): (T & { id: string })[] {
  const seen = new Map<string, number>();
  return entries.map((entry) => {
    const count = (seen.get(entry.key) ?? 0) + 1;
    seen.set(entry.key, count);
    return { ...entry, id: `${count}|${entry.key}` };
  });
}

/** Finds the log entry in a row of a query: the field with JSON, or else the message, or else the whole row. */
export function messageOf(fields: string[], row: string[]): string {
  const message = row[fields.indexOf("@message")];
  return [message ?? "", ...row].find(findJson) ?? (message || row.join("\t"));
}
