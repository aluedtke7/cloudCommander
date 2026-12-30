import type { Rotation } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
import { number } from "../lib/localized";
import { preferences, t } from "../lib/preferences.svelte";
import { stages } from "../lib/stages.svelte";
import { daysAgo } from "./secrets";

/** Writes the day of the last access, such as "yesterday" or "214 days ago". */
export function accessedText(date: string | null): string {
  if (!date) return t("secret.never");
  return new Intl.RelativeTimeFormat(preferences.view.activeLanguage, { numeric: "auto" }).format(-daysAgo(date, stages.now), "day");
}

/** Writes how often a secret is rotated. */
export function intervalText({ enabled, days, schedule }: Rotation): string {
  if (!enabled) return t("secret.rotation.off");
  if (days === 1) return t("secret.rotation.daily");
  return days ? t("secret.rotation.days", { count: number(days) }) : schedule || t("secret.rotation.on");
}
