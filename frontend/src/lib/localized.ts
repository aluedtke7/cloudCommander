import { duration } from "./format";
import { preferences } from "./preferences.svelte";
import { stages } from "./stages.svelte";

/** Writes a number in the active language. */
export function number(n: number): string {
  return n.toLocaleString(preferences.view.activeLanguage);
}

/** Writes how long something took, or has been running until now. */
export function lasted({ started, stopped }: { started: string | null; stopped: string | null }): string {
  if (!started) return "";
  const end = stopped ? new Date(stopped).getTime() : stages.now;
  return duration(end - new Date(started).getTime(), preferences.view.activeLanguage);
}
