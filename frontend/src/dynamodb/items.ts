import { IndexKind, Operator, type Condition, type Details, type Index, type Key, type Query } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
import { t } from "../lib/preferences.svelte";

/** A value with its type, as DynamoDB writes it in JSON. Numbers are text, so that none gets rounded. Bytes are base64. */
export type Value =
  | { S: string }
  | { N: string }
  | { B: string }
  | { BOOL: boolean }
  | { NULL: boolean }
  | { SS: string[] }
  | { NS: string[] }
  | { BS: string[] }
  | { L: Value[] }
  | { M: Attributes };
export type Attributes = { [name: string]: Value };
export type ValueType = "S" | "N" | "B" | "BOOL" | "NULL" | "SS" | "NS" | "BS" | "L" | "M";

export const typeOf = (value: Value): ValueType => Object.keys(value)[0] as ValueType;

/** Writes a value as JSON without its type. With an indent, each part gets its own line. */
export function plainJson(value: Value, indent = "", step = ""): string {
  const inner = indent + step;
  const block = (open: string, parts: string[], close: string) => {
    if (!parts.length) return open + close;
    return step ? `${open}\n${parts.map((part) => inner + part).join(",\n")}\n${indent}${close}` : `${open}${parts.join(", ")}${close}`;
  };
  if ("S" in value) return JSON.stringify(value.S);
  if ("N" in value) return value.N;
  if ("B" in value) return JSON.stringify(value.B);
  if ("BOOL" in value) return String(value.BOOL);
  if ("NULL" in value) return "null";
  if ("SS" in value) return block("[", value.SS.map((text) => JSON.stringify(text)), "]");
  if ("NS" in value) return block("[", value.NS, "]");
  if ("BS" in value) return block("[", value.BS.map((text) => JSON.stringify(text)), "]");
  if ("L" in value) return block("[", value.L.map((part) => plainJson(part, inner, step)), "]");
  return block("{", Object.entries(value.M).map(([name, part]) => `${JSON.stringify(name)}: ${plainJson(part, inner, step)}`), "}");
}

export const itemJson = (item: Attributes): string => plainJson({ M: item }, "", "  ");
/** Writes an item with the type of each value, as DynamoDB does. */
export const typedJson = (item: Attributes): string => JSON.stringify(item, undefined, 2);
export const itemsJson = (items: Attributes[]): string => `${plainJson({ L: items.map((M) => ({ M })) }, "", "  ")}\n`;

/** Returns an attribute of an item. Without the check, one called "constructor" would be found in every object. */
export const valueOf = (item: Attributes, name: string): Value | undefined => (Object.hasOwn(item, name) ? item[name] : undefined);

/** Writes a value on one line, text without quotes. */
export function lineOf(value: Value | undefined): string {
  if (!value) return "";
  return "S" in value ? value.S : plainJson(value);
}

/** What a list, a set or a map consists of, or nothing for other values. */
export function partsOf(value: Value): [name: string, value: Value][] | undefined {
  if ("M" in value) return Object.entries(value.M);
  if ("L" in value) return value.L.map((part, i) => [String(i), part]);
  if ("SS" in value) return value.SS.map((S, i) => [String(i), { S }]);
  if ("NS" in value) return value.NS.map((N, i) => [String(i), { N }]);
  if ("BS" in value) return value.BS.map((B, i) => [String(i), { B }]);
  return undefined;
}

/** When DynamoDB deletes an item, given the attribute for that in seconds. It ignores everything else. */
export function expiryOf(value: Value): Date | undefined {
  if (!("N" in value)) return undefined;
  const date = new Date(Number(value.N) * 1000);
  return Number.isNaN(date.getTime()) ? undefined : date;
}

const keyAttributes = ({ partition, sort }: { partition: Key[] | null; sort: Key[] | null }): Key[] => [...(partition ?? []), ...(sort ?? [])];

/** Where a query can look: the table, or one of its indexes. */
export const indexOf = ({ indexes }: Details, name: string): Index | undefined => indexes?.find((index) => index.name === name);
export const keysOf = (details: Details, index: string) => indexOf(details, index)?.keys ?? details.table.keys;

/** A vector index finds similar items, which needs another kind of query. */
export const searchable = ({ indexes }: Details): Index[] => (indexes ?? []).filter((index) => index.kind !== IndexKind.IndexVector);

/** Whether the items that an index returns may lack attributes. */
export function isPartial(details: Details, index: string): boolean {
  const found = indexOf(details, index);
  return !!found && found.projection !== "ALL";
}

/** What identifies an item in its table. */
export function keyOf(item: Attributes, { table }: Details): Attributes {
  return Object.fromEntries(keyAttributes(table.keys).filter(({ name }) => valueOf(item, name)).map(({ name }) => [name, item[name]]));
}

/** Names an item by the values of its key. */
export const titleOfItem = (item: Attributes, details: Details): string => Object.values(keyOf(item, details)).map(lineOf).join(", ");
export const keyText = (key: Attributes): string => Object.entries(key).map(([name, value]) => `${name} = ${lineOf(value)}`).join(", ");

/** What a new item begins with: its key, without values. */
export function emptyItem({ table }: Details): Attributes {
  const empty = ({ type }: Key): Value => (type === "N" ? { N: "0" } : type === "B" ? { B: "" } : { S: "" });
  return Object.fromEntries(keyAttributes(table.keys).map((key) => [key.name, empty(key)]));
}

/** Says what is wrong with the key of an item that the user has written, or nothing. The key of an old item has to stay. */
export function keyProblem(item: Attributes, { table }: Details, old?: Attributes): string {
  for (const { name, type } of keyAttributes(table.keys)) {
    const value = valueOf(item, name);
    if (old && JSON.stringify(value) !== JSON.stringify(valueOf(old, name))) return t("items.problem.key", { name });
    if (!value || lineOf(value) === "" || lineOf(value) === '""') return t("items.problem.value", { name });
    if (type && typeOf(value) !== type) return t("items.problem.type", { name, type: typeText(type as ValueType) });
  }
  return "";
}

export const typeText = (type: ValueType): string => t(`items.type.${type}`);

/** Writes the old and the new value of an attribute, with their types if these differ. */
export function changedText(before: Value | undefined, after: Value | undefined): [string, string] {
  const withType = !before || !after || typeOf(before) !== typeOf(after);
  const write = (value: Value | undefined) => (value ? `${lineOf(value)}${withType ? ` (${typeText(typeOf(value))})` : ""}` : "–");
  return [write(before), write(after)];
}

/** All attributes of the items. Those of the keys come first, the others in the order in which they occur. */
export function attributesOf(items: Attributes[], details: Details, index: string): string[] {
  const keys = [...keyAttributes(keysOf(details, index)), ...keyAttributes(details.table.keys)].map((key) => key.name);
  return [...new Set([...keys, ...items.flatMap((item) => Object.keys(item))])];
}

const keyOperators = [Operator.Equal, Operator.BeginsWith, Operator.Less, Operator.LessOrEqual, Operator.Greater, Operator.GreaterOrEqual, Operator.Between];
export const filterOperators = [Operator.Equal, Operator.NotEqual, Operator.Contains, Operator.BeginsWith, Operator.Less, Operator.LessOrEqual, Operator.Greater, Operator.GreaterOrEqual, Operator.Between, Operator.Exists, Operator.NotExists];

/** How a key can be compared. Numbers do not begin with anything. */
export const operatorsOf = ({ type }: Pick<Key, "type">): Operator[] => keyOperators.filter((operator) => type !== "N" || operator !== Operator.BeginsWith);

export const needsValue = (operator: Operator): boolean => operator !== Operator.Exists && operator !== Operator.NotExists;

/**
 * Begins a query, with a condition for each key. It takes over what fits from another query, as the
 * user may only want to look into another index, or the keys may have changed since.
 */
export function draftOf(details: Details, index: string, from?: Query): Query {
  const known = searchable(details).some((i) => i.name === index) ? index : "";
  const { partition, sort } = keysOf(details, known);
  const condition = (key: Key, operator: Operator): Condition => {
    const old = from?.keys?.find((c) => c.name === key.name && c.type === key.type);
    return { name: key.name, type: key.type, operator, value: old?.value ?? "", to: old?.to ?? "" };
  };
  const keys = [
    ...(partition ?? []).map((key) => condition(key, Operator.Equal)),
    ...(sort ?? []).map((key) => {
      const old = from?.keys?.find((c) => c.name === key.name && c.type === key.type);
      return condition(key, old?.operator ?? Operator.Equal);
    }),
  ];
  return { table: details.table.name, index: known, scan: from?.scan ?? false, keys, filters: from?.filters?.map((f) => ({ ...f })) ?? [], descending: from?.descending ?? false };
}

/** How many conditions of a draft count. Each key that sorts needs an exact value for the one before. */
export function usedKeys({ keys }: Query, partitions: number): number {
  let used = partitions;
  while (used < (keys?.length ?? 0) && keys![used].value) {
    used++;
    if (keys![used - 1].operator !== Operator.Equal) break;
  }
  return used;
}

/** Which conditions to show: those that count, and the next one the user may fill in. */
export function shownKeys(query: Query, partitions: number): number {
  const used = usedKeys(query, partitions);
  const last = query.keys?.[used - 1];
  return used > partitions && last?.operator !== Operator.Equal ? used : Math.min(used + 1, query.keys?.length ?? 0);
}

/** The query to send, without what the user has left empty. */
export function finished(query: Query, partitions: number): Query {
  return {
    ...query,
    keys: query.scan ? [] : (query.keys ?? []).slice(0, usedKeys(query, partitions)).map((c) => ({ ...c, to: c.operator === Operator.Between ? c.to : "" })),
    filters: (query.filters ?? []).map((c) => ({ ...c, name: c.name.trim(), value: needsValue(c.operator) ? c.value : "", to: c.operator === Operator.Between ? c.to : "" })),
    descending: !query.scan && query.descending,
  };
}

const isNumber = (text: string) => /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/.test(text);

/** Says what is missing in a query, or nothing if it can be sent. */
export function problemOf(query: Query, partitions: number): string {
  const { scan, keys, filters } = finished(query, partitions);
  if (!scan) {
    for (const { name, type, operator, value, to } of keys!) {
      const values = operator === Operator.Between ? [value, to] : [value];
      if (values.includes("")) return t("items.problem.value", { name });
      if (type === "N" && !values.every(isNumber)) return t("items.problem.number", { name });
    }
  }
  return filters!.some(({ name }) => name.split(".").includes("")) ? t("items.problem.filter") : "";
}

export const operatorText = (operator: Operator): string => t(`items.operator.${operator}` as Parameters<typeof t>[0]);

/** Describes a query on one line, such as "by-customer: customerId = C-1". */
export function queryText({ index, scan, keys, filters }: Query): string {
  const conditions = [...(scan ? [] : (keys ?? [])), ...(filters ?? [])].map(({ name, operator, value, to }) => {
    const text = `${name} ${operatorText(operator)}`;
    if (!needsValue(operator)) return text;
    return operator === Operator.Between ? t("items.between", { name, from: value, to }) : `${text} ${value}`;
  });
  return [...(index ? [`${index}:`] : []), ...(scan ? ["Scan"] : []), conditions.join(", ")].filter(Boolean).join(" ");
}
