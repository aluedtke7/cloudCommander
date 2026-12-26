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
  ) {}
}

class LogMenu {
  #logs = $state.raw<MenuLog[]>([]);

  /** The logs in the half the user works in, or else those in the other one. */
  get current(): MenuLog | undefined {
    return this.#logs.find((l) => l.pane.active) ?? this.#logs.find((l) => l.pane.visible);
  }

  add(log: MenuLog) {
    this.#logs = [...this.#logs, log];
  }

  remove(log: MenuLog) {
    this.#logs = this.#logs.filter((l) => l !== log);
  }
}

export const logMenu = new LogMenu();

/** Connects logs with the menus of the app, until leave is called. */
export function useLogMenu(run: (command: LogCommand) => void, pane: Pick<Pane, "active" | "visible"> = usePane()) {
  const log = new MenuLog(pane, run);
  logMenu.add(log);
  return {
    setJson: (json: boolean) => (log.json = json),
    leave: () => logMenu.remove(log),
  };
}
