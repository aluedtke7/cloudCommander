import { Kind, type Backup, type Filter, type Keys, type Measured, type Numbers, type Part, type Table } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
import { totalOf } from "../lib/history";

type History = (number | null)[] | null | undefined;

/** What CloudWatch counts on its own: a table and its global indexes. */
export const measuredOf = ({ name, indexes }: Pick<Table, "name" | "indexes">): Measured => ({ table: name, indexes });

/** What is known about a table besides the list. Both arrive later. */
export type More = { numbers?: Numbers; backup?: Backup };

export function isOfKind(table: Table, kind: Kind, { numbers, backup }: More): boolean {
  switch (kind) {
    case Kind.KindThrottled:
      return totalOf(numbers?.throttled) > 0;
    case Kind.KindStream:
      return !!table.stream;
    default:
      return !!backup && !backup.enabled && !backup.error;
  }
}

/** Whether a table is one of those the user wants to see. */
export function matches(table: Table, { kinds, search }: Filter, more: More): boolean {
  if (kinds?.length && !kinds.some((kind) => isOfKind(table, kind, more))) return false;
  const query = search.trim().toLowerCase();
  const { partition, sort } = table.keys;
  const texts = [table.name, ...[...(partition ?? []), ...(sort ?? [])].map((k) => k.name), ...(table.consumers ?? []).map((c) => c.name)];
  return texts.some((text) => text.toLowerCase().includes(query));
}

/** CloudWatch may be this many steps behind. */
const late = 2;

/** Turns the units of each step into units per minute. */
export const perMinute = (history: History, step: number): (number | null)[] => (history ?? []).map((n) => (n === null ? null : (n * 60) / step));

/** How many units were used per minute of late. A table that nobody uses has no numbers. */
export function latestPerMinute(history: History, step: number): number {
  return perMinute(history, step).slice(-1 - late).findLast((n) => n !== null) ?? 0;
}

/** Names keys in the order in which a query needs them, such as "customerId, createdAt". */
export const keysText = ({ partition, sort }: Keys): string => [...(partition ?? []), ...(sort ?? [])].map((k) => k.name).join(", ");

/** The parts of a table that were throttled, the worst first. */
export function throttledParts(parts: Part[] | null | undefined): { index: string; access: "reads" | "writes"; count: number }[] {
  return (parts ?? [])
    .flatMap(({ index, readThrottles, writeThrottles }) => [
      { index, access: "reads" as const, count: readThrottles ?? 0 },
      { index, access: "writes" as const, count: writeThrottles ?? 0 },
    ])
    .filter((part) => part.count > 0)
    .sort((a, b) => b.count - a.count);
}
