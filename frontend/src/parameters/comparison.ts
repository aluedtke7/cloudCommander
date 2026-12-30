import type { Parameter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { isIn, mappedName } from "./names";

/** Nobody has looked at secret values yet, and those that are unreadable are not known. */
export type Result = "different" | "missing" | "same" | "secret" | "unreadable";
/** Two parameters that belong together, in the order of the stages. One of them may be missing. */
export type Pair = { key: string; label: string; sides: [Parameter?, Parameter?]; result: Result };
export type Side = { stage: Pick<Stage, "pathName">; parameters: Parameter[] };
export type Comparison = { folders: [string, string]; pairs: Pair[] };

/**
 * Compares a folder of a stage with another one. A parameter of the same name
 * comes first, then the one whose name contains the other stage. So both what the
 * folder is called there and a folder of the same name count.
 */
export function compareFolders(folder: string, stage: Side, other: Side): Comparison {
  const mapped = mappedName(folder, stage.stage, other.stage);
  const folderOf = (p: Parameter) => [mapped, folder].find((f) => f !== undefined && isIn(f, p.name));

  const mine = stage.parameters.filter((p) => isIn(folder, p.name));
  const theirs = new Map(other.parameters.filter(folderOf).map((p) => [p.name, p]));
  const inMapped = [...theirs.values()].some((p) => folderOf(p) === mapped);
  const partners = new Map<Parameter, Parameter>();
  const join = (p: Parameter, name: string | undefined) => {
    const partner = name === undefined ? undefined : theirs.get(name);
    if (!partner || partners.has(p)) return;
    partners.set(p, partner);
    theirs.delete(partner.name);
  };
  for (const p of mine) join(p, p.name);
  for (const p of mine) join(p, mappedName(p.name, stage.stage, other.stage));

  const pairs = [
    ...mine.map((p) => pair(p.name.slice(folder.length + 1), p, partners.get(p))),
    ...[...theirs.values()].map((p) => pair(p.name.slice(folderOf(p)!.length + 1), undefined, p)),
  ];
  return { folders: [folder, mapped && inMapped ? mapped : folder], pairs: pairs.sort((a, b) => a.label.localeCompare(b.label) || a.key.localeCompare(b.key)) };
}

function pair(label: string, left: Parameter | undefined, right: Parameter | undefined): Pair {
  // With the versions, it tells whether the answer to a comparison still applies.
  const key = [left, right].map((p) => (p ? `${p.name}:${p.number}` : "")).join("|");
  return { key, label, sides: [left, right], result: resultOf(left, right) };
}

function resultOf(left: Parameter | undefined, right: Parameter | undefined): Result {
  if (!left || !right) return "missing";
  if (left.secret && right.secret) return "secret";
  if (left.type !== right.type) return "different";
  if (left.value === null || right.value === null) return "unreadable";
  return left.value === right.value ? "same" : "different";
}
