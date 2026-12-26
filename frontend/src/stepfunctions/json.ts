/** Everything JSON can hold. */
export type Json = null | boolean | number | string | ExactNumber | Json[] | { [key: string]: Json };

/** A number that JavaScript would round, such as a long ID. */
export class ExactNumber {
  constructor(readonly source: string) {}
}

/** Reads JSON. Text that is none comes back as a string. */
export function readJson(text: string): Json {
  try {
    // The third argument is missing in older browsers, which then round.
    return JSON.parse(text, (_key, value, context?: { source?: string }) =>
      typeof value === "number" && context?.source && isRounded(value, context.source)
        ? new ExactNumber(context.source)
        : value,
    ) as Json;
  } catch {
    return text;
  }
}

export function isJson(text: string): boolean {
  try {
    JSON.parse(text);
    return true;
  } catch {
    return false;
  }
}

function isRounded(value: number, source: string): boolean {
  return /^-?\d+$/.test(source) && !Number.isSafeInteger(value);
}

export function isObject(value: Json): value is { [key: string]: Json } {
  return typeof value === "object" && value !== null && !Array.isArray(value) && !(value instanceof ExactNumber);
}

/** Whether a value has parts of its own, which get their own lines. */
export function hasParts(value: Json): value is Json[] | { [key: string]: Json } {
  return Array.isArray(value) ? value.length > 0 : isObject(value) && Object.keys(value).length > 0;
}

export function equal(a: Json, b: Json): boolean {
  if (Array.isArray(a) && Array.isArray(b)) return a.length === b.length && a.every((v, i) => equal(v, b[i]));
  if (isObject(a) && isObject(b)) {
    const keys = Object.keys(a);
    return keys.length === Object.keys(b).length && keys.every((k) => Object.hasOwn(b, k) && equal(a[k], b[k]));
  }
  if (a instanceof ExactNumber && b instanceof ExactNumber) return a.source === b.source;
  return a === b;
}

/** Writes a value on one line. */
export function inline(value: Json): string {
  if (value instanceof ExactNumber) return value.source;
  if (Array.isArray(value)) return `[${value.map(inline).join(", ")}]`;
  if (!isObject(value)) return JSON.stringify(value);
  const fields = Object.entries(value).map(([k, v]) => `${JSON.stringify(k)}: ${inline(v)}`);
  return fields.length ? `{ ${fields.join(", ")} }` : "{}";
}
