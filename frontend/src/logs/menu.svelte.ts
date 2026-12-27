import { SvelteSet } from "svelte/reactivity";
import { usePane, type Pane } from "../lib/workspace.svelte";

const commands = ["next", "previous", "json", "copy", "save"] as const;

/** What the menus of the app offer for logs, as Go names it. */
export type LogCommand = (typeof commands)[number];

export function isLogCommand(command: string): command is LogCommand {
  return (commands as readonly string[]).includes(command);
}

/** Logs in a window that the menus can apply to. */
class MenuLog {
  /** Whether the marked entry has JSON. */
  json = $state(false);

  constructor(
    readonly pane: Pick<Pane, "active" | "visible">,
    readonly run: (command: LogCommand) => void,
    /** What the menus can do with it. */
    readonly offers: readonly LogCommand[],
  ) {}
}

class LogMenu {
  // Not a list in $state: while Svelte removes a view, that would still be without the logs that replace it.
  #logs = new SvelteSet<MenuLog>();

  /** The logs a command applies to: those in the half the user works in, or else those in the other one. */
  for(command: LogCommand): MenuLog | undefined {
    const logs = [...this.#logs].filter((l) => l.offers.includes(command));
    return logs.find((l) => l.pane.active) ?? logs.find((l) => l.pane.visible);
  }

  add(log: MenuLog) {
    this.#logs.add(log);
  }

  remove(log: MenuLog) {
    this.#logs.delete(log);
  }
}

export const logMenu = new LogMenu();

/** The short lists on the screen. */
const entryLists = new Set<{ pane: Pick<Pane, "active" | "visible">; unmark: () => void }>();

/** Connects logs with the menus of the app, until leave is called. */
export function useLogMenu(run: (command: LogCommand) => void, pane: Pick<Pane, "active" | "visible"> = usePane()) {
  const log = new MenuLog(pane, run, commands);
  logMenu.add(log);
  return {
    setJson: (json: boolean) => (log.json = json),
    leave: () => logMenu.remove(log),
  };
}

/**
 * Connects a short list of log entries with the menus. A view may have several, so a list only
 * takes part while one of its entries is marked: marking one there unmarks those in the same pane.
 */
export function useEntryMenu(run: (command: LogCommand) => void, unmark: () => void, pane: Pick<Pane, "active" | "visible"> = usePane()) {
  const log = new MenuLog(pane, run, ["json", "copy"]);
  const list = { pane, unmark };
  entryLists.add(list);
  return {
    mark(json: boolean) {
      for (const other of entryLists) if (other !== list && other.pane === pane) other.unmark();
      log.json = json;
      logMenu.add(log);
    },
    unmark: () => logMenu.remove(log),
    leave() {
      entryLists.delete(list);
      logMenu.remove(log);
    },
  };
}
