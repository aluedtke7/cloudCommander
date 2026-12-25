import de from "../locales/de.json";
import en from "../locales/en.json";

export type Key = keyof typeof en;

// Typing both files as Record<Key, string> makes a missing translation a type error.
const messages: Record<"de" | "en", Record<Key, string>> = { de, en };

/** Returns the text for key, with {name} placeholders filled from values. */
export function translate(language: "de" | "en", key: Key, values: Record<string, string> = {}): string {
  return messages[language][key].replace(/\{(\w+)\}/g, (placeholder, name: string) => values[name] ?? placeholder);
}
