import { Clipboard } from "@wailsio/runtime";
import { findJson } from "./entryJson";

type RowEvent = MouseEvent & { currentTarget: HTMLElement };

/** The context menu of texts that the user may have selected a part of, such as the entries of a log. */
export class EntryMenu {
  /** What the user had selected before the click that opens the menu. WebKit then selects a word itself. */
  #selection = "";

  get hasSelection(): boolean {
    return !!this.#selection;
  }

  rememberSelection(e: RowEvent) {
    if (e.button !== 2 && !e.ctrlKey) return;
    const selected = getSelection();
    // Something may still be selected elsewhere in the window.
    this.#selection = selected?.containsNode(e.currentTarget, true) ? selected.toString() : "";
  }

  /** Chooses the menu that Wails opens for an entry. Go has registered the menus by these names. */
  prepare(e: RowEvent, message: string) {
    this.choose(e, findJson(message) ? "log-entry-json" : "log-entry");
  }

  /** Chooses the menu with this name. */
  choose(e: RowEvent, name: string) {
    if (!this.#selection) getSelection()?.removeAllRanges();
    e.currentTarget.style.setProperty("--custom-contextmenu", name);
  }

  /** Copies the selected text, or else the whole one. */
  copy(message: string | undefined) {
    const text = this.#selection || message;
    if (text) Clipboard.SetText(text);
  }
}
