import { Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
import type { Content } from "../lib/contentMenu.svelte";
import { number } from "../lib/localized";
import { t } from "../lib/preferences.svelte";

/** The content of a version of a parameter. Without a number, it is the current one. */
export function parameterContent(stageId: string, name: string, version = 0): Content {
  return {
    stageId,
    name,
    load: () => Service.Content(stageId, name, version).then((value) => ({ ...value, label: t("parameter.version.of", { number: number(value.number) }) })),
  };
}
