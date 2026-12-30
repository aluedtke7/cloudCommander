import { Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
import type { Content } from "../lib/contentMenu.svelte";
import { secretName } from "../lib/format";

/** The content of a version of a secret. Without an ID, it is the current one. */
export function secretContent(stageId: string, arn: string, version = "", label = "AWSCURRENT"): Content {
  return { stageId, name: secretName(arn), load: () => Service.Reveal(stageId, arn, version).then((value) => ({ ...value, secret: true, label })) };
}
