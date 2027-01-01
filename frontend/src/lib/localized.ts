import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
import { dateTime, duration } from "./format";
import { isCustom } from "./period";
import { preferences, t } from "./preferences.svelte";
import { stages } from "./stages.svelte";

/** Writes a number in the active language. */
export function number(n: number): string {
  return n.toLocaleString(preferences.view.activeLanguage);
}

/** Writes a number with as many decimals as it needs, and a large one briefly. */
export function decimal(n: number): string {
  const size = Math.abs(n);
  if (size >= 100_000) return n.toLocaleString(preferences.view.activeLanguage, { notation: "compact", maximumFractionDigits: 1 });
  if (size > 0 && size < 1) return n.toLocaleString(preferences.view.activeLanguage, { maximumSignificantDigits: 2 });
  return n.toLocaleString(preferences.view.activeLanguage, { maximumFractionDigits: size < 100 ? 2 : 0 });
}

/** Writes a percentage, or a dash if it is not known. */
export function percent(value: number | null | undefined): string {
  return value == null ? "–" : `${value.toLocaleString(preferences.view.activeLanguage, { maximumFractionDigits: 0 })} %`;
}

/** Writes a percentage with a decimal, where small differences matter. */
export function precisePercent(value: number | null | undefined): string {
  return value == null ? "–" : `${value.toLocaleString(preferences.view.activeLanguage, { maximumFractionDigits: 1 })} %`;
}

/** Writes how long something took, or has been running until now. */
export function lasted({ started, stopped }: { started: string | null; stopped: string | null }): string {
  if (!started) return "";
  const end = stopped ? new Date(stopped).getTime() : stages.now;
  return duration(end - new Date(started).getTime(), preferences.view.activeLanguage);
}

const day = 24;

/** Writes a period such as "12 hours" or "3 days". */
export function period(hours: number): string {
  if (hours === 1) return t("filter.hour");
  if (hours <= day) return t("filter.hours", { count: String(hours) });
  return t("filter.days", { count: String(hours / day) });
}

/** Writes what a list or a number is about: "3 days", or the begin and the end. */
export function rangeText(range: Range): string {
  if (!isCustom(range)) return period(range.hours);
  return [range.from, range.to].map((at) => dateTime(new Date(at!), preferences.view.activeLanguage)).join(" – ");
}
