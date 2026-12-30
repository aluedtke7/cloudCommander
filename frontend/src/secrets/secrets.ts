import { Kind, type Details, type Filter, type Secret } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
import { withLineBreaksOf } from "../parameters/edit";
import { inline, isJson, isObject, readJson, type Json } from "../stepfunctions/json";

const hour = 3_600_000;
const day = 24 * hour;

/** A secret that nobody has read for this many days may no longer be needed. Each one costs money. */
export const unusedDays = 90;

/** For how many days AWS lets a secret be restored after its deletion. */
export const recoveryDays = { least: 7, most: 30 };

/** How many days ago something was. AWS only names the day, in UTC. */
export const daysAgo = (date: string, now: number): number => Math.max(0, Math.floor(now / day) - Math.floor(new Date(date).getTime() / day));

/** Whether a secret should have been rotated already. AWS does not say that a rotation has failed. */
export function isOverdue({ rotation, deleted }: Secret, now: number): boolean {
  return !deleted && rotation.enabled && !!rotation.next && new Date(rotation.next).getTime() < now;
}

/** Whether nobody has read a secret for long. One that was never read counts from its creation. */
export function isUnused({ accessed, created }: Secret, now: number): boolean {
  const last = accessed ?? created;
  return !!last && daysAgo(last, now) >= unusedDays;
}

export function isOfKind(secret: Secret, kind: Kind, now: number): boolean {
  switch (kind) {
    case Kind.KindOverdue:
      return isOverdue(secret, now);
    case Kind.KindUnrotated:
      return !secret.rotation.enabled && !secret.deleted;
    case Kind.KindUnused:
      return isUnused(secret, now);
    default:
      return !!secret.deleted;
  }
}

/** Whether a secret is one of those the user wants to see. */
export function matches(secret: Secret, { kinds, search }: Filter, now: number): boolean {
  if (kinds?.length && !kinds.some((kind) => isOfKind(secret, kind, now))) return false;
  return secret.name.toLowerCase().includes(search.trim().toLowerCase());
}

/** A rotation takes some minutes. What has not ended after this time has probably failed. */
const rotationTime = hour;

/** What the user should know about the rotation: it is going on, has stopped in between, or has not begun in time. */
export function rotationProblem({ secret, versions }: Details, now: number): "running" | "stuck" | "overdue" | undefined {
  if (secret.deleted) return undefined;
  const unfinished = versions?.find((v) => v.unfinished);
  if (unfinished) return unfinished.created && now - new Date(unfinished.created).getTime() < rotationTime ? "running" : "stuck";
  return isOverdue(secret, now) ? "overdue" : undefined;
}

export type Field = { name: string; value: string; /** Whether it may be on the screen without being asked for. */ harmless: boolean };

/** What the secrets of databases usually contain besides the password. Everything else may be confidential. */
const harmlessNames = new Set(["username", "user", "host", "port", "dbname", "database", "engine", "dbinstanceidentifier", "dbclusteridentifier"]);

/** Splits a secret with keys and values into its fields, or returns nothing if it has another form. */
export function fieldsOf(text: string): Field[] | undefined {
  const content = readJson(text);
  if (!isObject(content) || !Object.keys(content).length) return undefined;
  return Object.entries(content).map(([name, value]) => ({
    name,
    value: fieldText(value),
    // An object or a list may have a password in it, whatever it is called.
    harmless: harmlessNames.has(name.toLowerCase()) && !isObject(value) && !Array.isArray(value),
  }));
}

const fieldText = (value: Json) => (typeof value === "string" ? value : inline(value));

/** Whether the user has given a field another value. */
const isEdit = ({ value, harmless }: Field, edited: string | undefined): edited is string =>
  edited !== undefined && edited !== value && (harmless || edited !== "");

/**
 * Finds where the values of the fields are in the text of a JSON object. If a name occurs twice, the last
 * one counts, as it does for everybody who reads the JSON.
 */
function placesOf(text: string): Map<string, { start: number; end: number }> {
  const places = new Map<string, { start: number; end: number }>();
  let depth = 0;
  let name = "";
  let start = -1; // of the value, or -1 before the colon
  for (const { 0: token, index } of text.matchAll(/"(?:[^"\\]|\\.)*"|[{}[\]:,]|[^\s{}[\]:,"]+/g)) {
    if (depth === 1 && (token === "," || token === "}")) start = -1;
    if (token === "}" || token === "]") depth--;
    if (depth === 1 && token === ":") start = 0;
    else if (depth === 1 && start < 0 && token.startsWith('"')) name = JSON.parse(token) as string;
    else if (depth === 1 && start >= 0 && token !== ",") {
      if (token === "{" || token === "[") start = index;
      else places.set(name, { start: token === "}" || token === "]" ? start : index, end: index + token.length });
    }
    if (token === "{" || token === "[") depth++;
  }
  return places;
}

/**
 * Returns a secret with other values for some of its fields, given by their names. A hidden field that
 * was left empty keeps its value. Returns nothing if a number or an object would no longer be JSON.
 * Only the text of these values changes, because writing all of it anew could round other numbers.
 */
export function withFields(text: string, edited: Record<string, string>): string | undefined {
  const fields = fieldsOf(text);
  const content = readJson(text);
  if (!fields || !isObject(content)) return undefined;
  const places = placesOf(text);
  const changes: { start: number; end: number; next: string }[] = [];
  for (const field of fields) {
    const next = Object.hasOwn(edited, field.name) ? edited[field.name] : undefined;
    if (!isEdit(field, next)) continue;
    const isText = typeof content[field.name] === "string";
    if (!isText && !isJson(next)) return undefined;
    changes.push({ ...places.get(field.name)!, next: isText ? JSON.stringify(withLineBreaksOf(field.value, next)) : next.trim() });
  }
  // From the end, so that the places before stay right.
  changes.sort((a, b) => b.start - a.start);
  return changes.reduce((result, { start, end, next }) => result.slice(0, start) + next + result.slice(end), text);
}
