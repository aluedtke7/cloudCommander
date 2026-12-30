import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";

/**
 * What a parameter or a folder is called in another stage: the parts that name
 * the stage name the other one there. Undefined if that makes no difference.
 */
export function mappedName(name: string, from: Pick<Stage, "pathName">, to: Pick<Stage, "pathName">): string | undefined {
  const { pathName: old } = from;
  const { pathName: next } = to;
  if (!old || !next) return undefined;
  const mapped = name.split("/").map((part) => (part === old ? next : part)).join("/");
  return mapped === name ? undefined : mapped;
}

/** Whether something is in a folder or in one below it. */
export const isIn = (folder: string, name: string): boolean => name.startsWith(folder + "/");
