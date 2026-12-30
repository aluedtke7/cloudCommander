import type { CancellablePromise } from "@wailsio/runtime";
import { EntryMenu } from "../logs/entryMenu";

/** What the user wants to see. */
export type ContentValue = {
  text: string;
  /** Whether it is no text. It is encoded as Base64 then. */
  binary?: boolean;
  /** Whether it must not stay on the screen for long. */
  secret: boolean;
  /** What the version is called. */
  label: string;
};

/** The value of a parameter or a secret, in one of its versions. */
export type Content = {
  stageId: string;
  /** The name of the parameter or secret. */
  name: string;
  load: () => CancellablePromise<ContentValue>;
};

type ElementEvent = MouseEvent & { currentTarget: HTMLElement };

const commands = ["showContent", "copyContent"] as const;

/** What the context menus offer for values, as Go names it. */
export type ContentCommand = (typeof commands)[number];

export function isContentCommand(command: string): command is ContentCommand {
  return (commands as readonly string[]).includes(command);
}

/** The context menu for the content of parameters and secrets, and the window it opens. */
class ContentMenu {
  /** What the window shows, or nothing if it is closed. */
  opened = $state.raw<Content>();
  /** What the menu that is open is about. */
  target: Content | undefined;
  #text: string | undefined;
  #entry = new EntryMenu();

  rememberSelection = (e: ElementEvent) => this.#entry.rememberSelection(e);

  /**
   * Chooses the menu for a content, or for a place that has none to show. It can copy what the user
   * has selected, or else the text, if there is any on the screen.
   */
  offer(e: ElementEvent, target: Content | undefined, text?: string) {
    this.target = target;
    this.#text = text;
    const copies = text !== undefined || this.#entry.hasSelection;
    // Without a name, the web view would offer its own menu for a selection, but there is none then.
    this.#entry.choose(e, target ? (copies ? "content-copy" : "content") : copies ? "content-text" : "");
  }

  run(command: ContentCommand) {
    if (command === "showContent") this.opened = this.target;
    else this.#entry.copy(this.#text);
  }
}

export const contentMenu = new ContentMenu();
