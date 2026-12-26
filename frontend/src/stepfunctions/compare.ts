import { equal, hasParts, inline, isJson, isObject, readJson, type Json } from "./json";

export type Change = "changed" | "added" | "removed";
export type Side = { line: number; text: string };
/** A line of both values, next to each other. */
export type Row = { left?: Side; right?: Side; change?: Change; path: string };
/** A value that is not the same. The texts are missing where there is none. */
export type Difference = { path: string; left?: string; right?: string; row: number };
export type Comparison = { rows: Row[]; differences: Difference[] };

/** Puts two values side by side. Without a second one, it lists the lines of the first. */
export function compare(left: Json, right?: Json): Comparison {
  const writer = new Writer(right !== undefined);
  if (right === undefined) writer.only("left", left, root);
  else writer.both(left, right, root);
  return { rows: writer.rows, differences: writer.differences };
}

/** Writes JSON over several lines. Other text stays as it is. */
export function pretty(text: string): string {
  if (!isJson(text)) return text;
  return compare(readJson(text)).rows.map((r) => r.left!.text).join("\n");
}

/** Compares two values of which either may be missing. */
export function sideBySide(left?: Json, right?: Json): Comparison {
  if (left !== undefined) return compare(left, right);
  if (right === undefined) return { rows: [], differences: [] };
  return { rows: compare(right).rows.map(({ left, path }) => ({ right: left, path })), differences: [] };
}

/** Where a value stands. */
type Place = { path: string; label: string; depth: number; lastLeft: boolean; lastRight: boolean };
const root: Place = { path: "", label: "", depth: 0, lastLeft: true, lastRight: true };

class Writer {
  rows: Row[] = [];
  differences: Difference[] = [];
  #lines = { left: 0, right: 0 };

  constructor(readonly comparing: boolean) {}

  both(left: Json, right: Json, place: Place) {
    const alike = hasParts(left) && hasParts(right) && Array.isArray(left) === Array.isArray(right);
    if (alike) {
      this.#container(left, right, place);
      return;
    }
    if (equal(left, right)) {
      const text = place.label + inline(left);
      this.#row(place, text + comma(place.lastLeft), text + comma(place.lastRight));
      return;
    }
    this.#difference(place.path, left, right);
    this.#replaced(write(left, place, place.lastLeft), write(right, place, place.lastRight), place.path);
  }

  /** Writes a value that the other side does not have. */
  only(side: "left" | "right", value: Json, place: Place) {
    const change = this.comparing ? (side === "left" ? "removed" : "added") : undefined;
    if (change) this.#difference(place.path, ...(side === "left" ? ([value, undefined] as const) : ([undefined, value] as const)));
    for (const text of write(value, place, side === "left" ? place.lastLeft : place.lastRight)) {
      this.rows.push({ [side]: this.#side(side, text), change, path: place.path });
    }
  }

  #container(left: Json, right: Json, place: Place) {
    const [open, close] = Array.isArray(left) ? "[]" : "{}";
    this.#row(place, place.label + open, place.label + open);
    for (const part of pairs(left, right)) {
      const inner = {
        path: place.path ? `${place.path}${part.path}` : part.path.replace(/^\./, ""),
        label: indent(place.depth + 1) + part.label,
        depth: place.depth + 1,
        lastLeft: part.lastLeft,
        lastRight: part.lastRight,
      };
      if (part.left !== undefined && part.right !== undefined) this.both(part.left, part.right, inner);
      else if (part.left !== undefined) this.only("left", part.left, inner);
      else this.only("right", part.right!, inner);
    }
    this.#row(place, indent(place.depth) + close + comma(place.lastLeft), indent(place.depth) + close + comma(place.lastRight));
  }

  #replaced(left: string[], right: string[], path: string) {
    for (let i = 0; i < Math.max(left.length, right.length); i++) {
      this.rows.push({
        ...(i < left.length && { left: this.#side("left", left[i]) }),
        ...(i < right.length && { right: this.#side("right", right[i]) }),
        change: "changed",
        path,
      });
    }
  }

  #row(place: Place, left: string, right: string) {
    this.rows.push({ left: this.#side("left", left), right: this.#side("right", right), path: place.path });
  }

  #side(side: "left" | "right", text: string): Side {
    return { line: ++this.#lines[side], text };
  }

  #difference(path: string, left?: Json, right?: Json) {
    this.differences.push({
      path,
      left: left === undefined ? undefined : inline(left),
      right: right === undefined ? undefined : inline(right),
      row: this.rows.length,
    });
  }
}

const indent = (depth: number) => "  ".repeat(depth);
const comma = (last: boolean) => (last ? "" : ",");

type Pair = { path: string; label: string; left?: Json; right?: Json; lastLeft: boolean; lastRight: boolean };

/** Matches the parts of two objects by key, those of two lists by position. */
function pairs(left: Json, right: Json): Pair[] {
  const matched = isObject(left) && isObject(right) ? byKey(left, right) : byPosition(left as Json[], right as Json[]);
  const last = (side: "left" | "right") => matched.findLastIndex((p) => p[side] !== undefined);
  const [lastLeft, lastRight] = [last("left"), last("right")];
  return matched.map((p, i) => ({ ...p, lastLeft: i === lastLeft, lastRight: i === lastRight }));
}

type Match = Omit<Pair, "lastLeft" | "lastRight">;

function byKey(left: { [key: string]: Json }, right: { [key: string]: Json }): Match[] {
  const keys = [...Object.keys(left), ...Object.keys(right).filter((k) => !Object.hasOwn(left, k))];
  return keys.map((k) => ({
    path: /^[\w-]+$/.test(k) ? `.${k}` : `[${JSON.stringify(k)}]`,
    label: `${JSON.stringify(k)}: `,
    // Every object inherits names such as "constructor".
    left: Object.hasOwn(left, k) ? left[k] : undefined,
    right: Object.hasOwn(right, k) ? right[k] : undefined,
  }));
}

/** Equal parts at both ends belong together, so an insertion moves nothing else. */
function byPosition(left: Json[], right: Json[]): Match[] {
  const shorter = Math.min(left.length, right.length);
  let head = 0;
  while (head < shorter && equal(left[head], right[head])) head++;
  let tail = 0;
  while (tail < shorter - head && equal(left.at(-1 - tail)!, right.at(-1 - tail)!)) tail++;
  const match = (i: number | undefined, j: number | undefined): Match => ({
    path: `[${i ?? j}]`,
    label: "",
    left: i === undefined ? undefined : left[i],
    right: j === undefined ? undefined : right[j],
  });
  const middle = Math.max(left.length, right.length) - head - tail;
  return [
    ...Array.from({ length: head }, (_, i) => match(i, i)),
    ...Array.from({ length: middle }, (_, i) => {
      const at = head + i;
      return match(at < left.length - tail ? at : undefined, at < right.length - tail ? at : undefined);
    }),
    ...Array.from({ length: tail }, (_, i) => match(left.length - tail + i, right.length - tail + i)),
  ];
}

/** Writes a value on as many lines as it needs. */
function write(value: Json, { label, depth }: Pick<Place, "label" | "depth">, last: boolean): string[] {
  if (!hasParts(value)) return [label + inline(value) + comma(last)];
  const [open, close] = Array.isArray(value) ? "[]" : "{}";
  const parts = Array.isArray(value)
    ? value.map((v) => ["", v] as const)
    : Object.entries(value).map(([k, v]) => [`${JSON.stringify(k)}: `, v] as const);
  return [
    label + open,
    ...parts.flatMap(([name, v], i) =>
      write(v, { label: indent(depth + 1) + name, depth: depth + 1 }, i === parts.length - 1),
    ),
    indent(depth) + close + comma(last),
  ];
}

/** A row to show, or the number of equal ones that are left out. */
export type Shown = Row | { skipped: number };

/** Leaves out equal rows that are far from any difference. */
export function condense(rows: Row[], context = 2): Shown[] {
  const near = new Set<number>();
  rows.forEach((row, i) => {
    if (row.change) for (let j = i - context; j <= i + context; j++) near.add(j);
  });
  const shown: Shown[] = [];
  rows.forEach((row, i) => {
    const last = shown.at(-1);
    if (near.has(i)) shown.push(row);
    else if (last && "skipped" in last) last.skipped++;
    else shown.push({ skipped: 1 });
  });
  return shown;
}
