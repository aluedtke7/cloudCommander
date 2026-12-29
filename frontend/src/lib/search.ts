import type { Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
import { nameOf } from "./format";
import { awsServices, routeTo, serviceOf, type AwsService } from "./routes";

/** A resource with the stage it is in. */
export type Found = { stageId: string; resource: Resource };

/** Resources of the same kind and name, one for every stage that has it. */
export type Hit = { key: string; name: string; places: Found[] };

export type HitGroup = { service: AwsService; hits: Hit[]; more: number };

/** More rows are no help, a longer query is. */
const maxHits = 8;

export function words(query: string): string[] {
  return query.toLowerCase().split(/\s+/).filter(Boolean);
}

/** Orders by how well a name matches: as a whole, at its beginning, or anywhere. */
export function rank(name: string, query: string): number {
  const lower = name.toLowerCase();
  return lower === query ? 0 : lower.startsWith(query) ? 1 : 2;
}

/** Finds the resources whose names contain all words. The stages keep their order. */
export function findResources(all: Found[], query: string): HitGroup[] {
  const wanted = words(query);
  if (!wanted.length) return [];
  const hits = new Map<string, Hit>();
  for (const found of all) {
    const { kind, name, parent } = found.resource;
    const lower = name.toLowerCase();
    if (!wanted.every((word) => lower.includes(word))) continue;
    const key = `${kind}|${name}|${nameOf(parent)}`;
    const hit = hits.get(key) ?? { key, name, places: [] };
    hit.places.push(found);
    hits.set(key, hit);
  }
  const whole = wanted.join(" ");
  const sorted = [...hits.values()].sort((a, b) => rank(a.name, whole) - rank(b.name, whole) || a.name.localeCompare(b.name));
  return awsServices.flatMap((service) => {
    const own = sorted.filter(({ places: [{ stageId, resource }] }) => serviceOf(routeTo(stageId, resource).view) === service);
    return own.length ? [{ service, hits: own.slice(0, maxHits), more: Math.max(0, own.length - maxHits) }] : [];
  });
}

/** Splits a text so that every second part matches a word of the query. */
export function highlight(text: string, query: string): string[] {
  const wanted = words(query).map((word) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  // A group in the pattern keeps what it matches.
  return wanted.length ? text.split(new RegExp(`(${wanted.join("|")})`, "i")) : [text];
}

/** What a pasted ID of an execution tells about it. A name that looks like others is only a guess. */
export type ExecutionId = { name: string; guess?: boolean } | { arn: string; region: string; account: string };

export function readExecutionId(text: string): ExecutionId | undefined {
  const query = text.trim();
  const [, region, account] = /^arn:[\w-]+:states:([\w-]+):(\d{12}):execution:[^\s:]+:[^\s:]+$/.exec(query) ?? [];
  if (region) return { arn: query, region, account };
  if (/^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}(_[0-9a-f-]{36})?$/i.test(query)) return { name: query };
  // Whoever starts an execution may choose its name. These have a number to be unique. AWS does not allow the other characters.
  if (/^[^\s<>{}[\]?*"#%\\^|~`$&,;:/]{6,80}$/.test(query) && /\d/.test(query)) return { name: query, guess: true };
  return undefined;
}
