import { ScanState, Trait, UseKind, type Filter, type Image, type Overview, type Placement, type Repository, type Scan, type Use, type Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr";
import type { IconName } from "../lib/Icon.svelte";
import type { Route } from "../lib/navigation.svelte";

/** An overview, or why it could not be read. */
export type RepositoryDetails = Overview & { error?: string };

/** The scan of an image, or why it could not be read. */
export type ImageScan = { scan?: Scan; error?: string };

export const isVulnerable = (scan: Scan | null | undefined): boolean => !!scan && scan.critical + scan.high > 0;

/** What the stages run of a repository, or why it could not be read. */
export type Places = { placements: Placement[]; error?: string };

/** How many images the newest one in a stage is behind that of another stage. Undefined if nothing runs there, or it is not certain. */
export const lagOf = ({ versions }: Placement): number | undefined => versions?.[0]?.behind ?? undefined;

/** Whether a repository has a trait. What is not known yet does not count. */
export function hasTrait(trait: Trait, details: RepositoryDetails | undefined, places: Places | undefined): boolean {
  const placements = places?.error ? [] : (places?.placements ?? []);
  switch (trait) {
    case Trait.TraitVulnerable:
      return isVulnerable(details?.scan);
    case Trait.TraitBehind:
      return placements.some((p) => (lagOf(p) ?? 0) > 0);
    case Trait.TraitUnused:
      return placements.length > 0 && placements.every((p) => !p.versions?.length && !p.error);
    default:
      return false;
  }
}

/** Whether a repository is one of those the user wants to see. */
export function matches({ name }: Repository, { traits, search }: Filter, details: RepositoryDetails | undefined, places: Places | undefined): boolean {
  if (traits?.length && !traits.some((trait) => hasTrait(trait, details, places))) return false;
  const query = search.trim().toLowerCase();
  return [name, ...(details?.newest?.tags ?? [])].some((text) => text.toLowerCase().includes(query));
}

/** Names an image by its tags, or returns nothing if it has none. */
export const tagsOf = ({ tags }: Image): string => (tags ?? []).join(", ");

/** Names an image that a stage runs. */
export function versionName({ tag, digest, uses }: Version): string {
  return tag || shortDigest(digest || uses?.[0]?.digest || "");
}

/** Whether something gets an image from this repository, and not a copy from another one. */
export function comesFrom({ uri }: Repository, { address }: Use): boolean {
  return address.startsWith(`${uri}:`) || address.startsWith(`${uri}@`) || address === uri;
}

/** Returns the view of what runs an image. */
export function routeOfUse(stageId: string, { kind, name, arn, cluster }: Use): Route {
  if (kind === UseKind.UseFunction) return { stageId, view: "function", function: arn };
  if (kind === UseKind.UseTask) return { stageId, view: "cluster", cluster };
  return { stageId, view: "service", cluster, service: `${cluster.replace(":cluster/", ":service/")}/${name}` };
}

/** Shortens a digest like sha256:b0e6…41cc. */
export function shortDigest(digest: string): string {
  const [algorithm, hash = ""] = digest.split(":");
  return hash.length > 12 ? `${algorithm}:${hash.slice(0, 4)}…${hash.slice(-4)}` : digest;
}

/** Returns where to pull an image from. */
export function addressOf({ uri }: Repository, { digest, tags }: Image): string {
  return tags?.length ? `${uri}:${tags[0]}` : `${uri}@${digest}`;
}

export type Tone = "bad" | "warn" | "ok" | "muted";
/** A part of the result of a scan. The key belongs to a text, which may contain the count. */
export type ScanPart = { key: `scan.${string}`; count: number; tone: Tone; icon?: IconName };

/** Whether a scan has a result. Without one, an image must not look as if it were safe. */
export const hasResult = ({ state }: Scan): boolean => state === ScanState.ScanDone || state === ScanState.ScanOutdated;

/** Tells the most important things about a scan. */
export function scanParts(scan: Scan): ScanPart[] {
  if (!hasResult(scan)) {
    const failed = scan.state === ScanState.ScanFailed;
    return [{ key: `scan.${scan.state}`, count: 0, tone: failed ? "warn" : "muted", icon: failed ? "warning" : undefined }];
  }
  const parts: ScanPart[] = [];
  if (scan.critical) parts.push({ key: "scan.critical", count: scan.critical, tone: "bad", icon: "cross" });
  if (scan.high) parts.push({ key: "scan.high", count: scan.high, tone: "warn", icon: "warning" });
  if (parts.length) return parts;
  if (scan.medium) return [{ key: "scan.medium", count: scan.medium, tone: "muted" }];
  if (scan.low + scan.other) return [{ key: "scan.low", count: scan.low + scan.other, tone: "muted" }];
  return [{ key: "scan.clean", count: 0, tone: "ok", icon: "ok" }];
}

/** How to show the severity of a finding. AWS may use others than these. */
export function severityLook(severity: string): { key?: `severity.${string}`; tone: Tone; icon?: IconName } {
  switch (severity) {
    case "CRITICAL":
      return { key: "severity.critical", tone: "bad", icon: "cross" };
    case "HIGH":
      return { key: "severity.high", tone: "warn", icon: "warning" };
    case "MEDIUM":
      return { key: "severity.medium", tone: "muted" };
    case "LOW":
      return { key: "severity.low", tone: "muted" };
    case "INFORMATIONAL":
      return { key: "severity.informational", tone: "muted" };
    default:
      return { tone: "muted" };
  }
}
