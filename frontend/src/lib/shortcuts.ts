import { System } from "@wailsio/runtime";
import { t } from "./preferences.svelte";

/** The keys on macOS and on other systems. The menu in menu.go has the same. */
const shortcuts = {
  settings: ["⌘,", "Ctrl+,"],
  newTab: ["⌘T", "Ctrl+T"],
  closeTab: ["⌘W", "Ctrl+W"],
  showTabs: ["⇧⌘T", "Ctrl+Shift+T"],
  search: ["⌘F", "Ctrl+F"],
  back: ["⌥←", "Alt+←"],
  forward: ["⌥→", "Alt+→"],
  splitRight: ["⌘D", "Ctrl+D"],
  splitDown: ["⇧⌘D", "Ctrl+Shift+D"],
  sidebar: ["⌃⌘S", "Ctrl+Shift+S"],
  next: ["⌘G", "F8"],
  previous: ["⇧⌘G", "Shift+F8"],
  save: ["⌘S", "Ctrl+S"],
  cancel: ["Esc", "Esc"], // not in the menu, the dialogs and windows handle it
} as const;

export type Shortcut = keyof typeof shortcuts;

/** The keys for a command, as they are written on the keyboard. */
export function keysOf(command: Shortcut): string {
  const [mac, other] = shortcuts[command];
  return System.IsMac() ? mac : other.replace("Ctrl", t("key.ctrl")).replace("Shift", t("key.shift"));
}

/** Adds the keys for a command to the label of its button. */
export function withKeys(label: string, command: Shortcut): string {
  // Wails 3.2.0 does not recognize the comma on Windows.
  if (command === "settings" && System.IsWindows()) return label;
  return `${label} (${keysOf(command)})`;
}
