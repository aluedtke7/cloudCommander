import { Kind, type Filter, type Parameter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";

/** A parameter counts as changed lately for this long. */
const recent = 7 * 24 * 3_600_000;

export function isOfKind({ secret, changed }: Parameter, kind: Kind, now: number): boolean {
  if (kind === Kind.KindSecret) return secret;
  return !!changed && now - new Date(changed).getTime() < recent;
}

/** Whether a parameter is one of those the user wants to see. */
export function matches(parameter: Parameter, { kinds, search }: Pick<Filter, "kinds" | "search">, now: number): boolean {
  if (kinds?.length && !kinds.some((kind) => isOfKind(parameter, kind, now))) return false;
  const query = search.trim().toLowerCase();
  return [parameter.name, parameter.value ?? ""].some((text) => text.toLowerCase().includes(query));
}

export type FolderRow = { folder: string; label: string; depth: number; count: number; open: boolean };
export type ParameterRow = { parameter: Parameter; label: string; depth: number };

type Node = { folders: Map<string, Node>; parameters: ParameterRow[]; count: number };

const newNode = (): Node => ({ folders: new Map(), parameters: [], count: 0 });

/** Arranges parameters by the paths in their names. Closed folders hide what is in them. */
export function treeRows(parameters: Parameter[], isOpen: (folder: string) => boolean): (FolderRow | ParameterRow)[] {
  const root = newNode();
  for (const parameter of parameters) {
    const parts = parameter.name.split("/").filter(Boolean);
    const label = parts.pop() ?? parameter.name;
    let node = root;
    for (const part of parts) {
      node = node.folders.get(part) ?? node.folders.set(part, newNode()).get(part)!;
      node.count++;
    }
    node.parameters.push({ parameter, label, depth: parts.length });
  }
  const rows: (FolderRow | ParameterRow)[] = [];
  const add = (node: Node, path: string, depth: number) => {
    for (const [part, child] of [...node.folders].sort(([a], [b]) => a.localeCompare(b))) {
      const folder = `${path}/${part}`;
      const open = isOpen(folder);
      rows.push({ folder, label: depth ? part : folder, depth, count: child.count, open });
      if (open) add(child, folder, depth + 1);
    }
    rows.push(...node.parameters);
  };
  add(root, "", 0);
  return rows;
}
