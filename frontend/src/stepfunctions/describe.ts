import type { StepTasks } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import type { Key } from "../lib/i18n";
import { number } from "../lib/localized";
import { t } from "../lib/preferences.svelte";
import { taskStates } from "./tasks";

/** Writes the results of a step, such as "Export: 2 failed, 48 succeeded". */
export function describe({ step, counts }: StepTasks): string {
  const parts = taskStates
    .filter((state) => counts[state])
    .map((state) => `${number(counts[state])} ${t(`tasks.${state}` as Key)}`);
  return `${step}: ${parts.join(", ")}`;
}
