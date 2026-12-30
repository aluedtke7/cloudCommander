import { isJson } from "../stepfunctions/json";

/** A text field only knows \n. The new value keeps the line breaks of the old one. */
export function withLineBreaksOf(old: string, edited: string): string {
  const plain = (text: string) => text.replaceAll("\r\n", "\n");
  if (plain(edited) === plain(old)) return old;
  return old.includes("\r\n") ? plain(edited).replaceAll("\n", "\r\n") : edited;
}

/** Whether a value was JSON with a structure, but the new one no longer is any. */
export function breaksJson(old: string, edited: string): boolean {
  return /^\s*[[{]/.test(old) && isJson(old) && !isJson(edited);
}
