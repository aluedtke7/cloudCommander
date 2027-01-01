import { Form, Kind, type Cache, type Details, type Filter, type Measured, type Numbers, type Pressure, type Shard } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/elasticache";
import { latestOf } from "../lib/history";
import type { Key } from "../lib/i18n";
import { number } from "../lib/localized";
import { t } from "../lib/preferences.svelte";

const engines: Record<string, string> = { valkey: "Valkey", redis: "Redis OSS", memcached: "Memcached" };

/** Names an engine with its version, which is missing without a permission. */
export const engineText = ({ engine, version }: Pick<Cache, "engine" | "version">): string => `${engines[engine] ?? engine} ${version}`.trim();

export const shardsText = (count: number): string => (count === 1 ? t("caches.shard") : t("caches.shards", { count: number(count) }));

/** Describes how a cache is built, such as "2 shards, 4 nodes". */
export function buildText({ form, shards, nodes }: Cache): string {
  if (form === Form.FormServerless) return "Serverless";
  const count = nodes?.length ?? 0;
  const nodeText = count === 1 ? t("caches.node") : t("caches.nodes", { count: number(count) });
  return shards ? `${shardsText(shards)}, ${nodeText}` : nodeText;
}

/** What CloudWatch needs to know about a cache. */
export const measuredOf = ({ name, form, engine, nodes }: Cache): Measured => ({ name, form, engine, nodes });

/** From how many percent on the memory counts as full. */
const full = 90;

/** Whether a cache deletes entries, or will soon have to. */
export const isFull = (numbers: Numbers | undefined): boolean => !!numbers?.pressure || (latestOf(numbers?.memory) ?? 0) >= full;

/** The shards in which a replica can take over, if the cache does that by itself. */
export function replicatedShards({ cache, shards, failover }: Pick<Details, "cache" | "shards" | "failover">): Shard[] {
  if (!failover || cache.form !== Form.FormGroup) return [];
  return (shards ?? []).filter(({ id }) => (cache.nodes ?? []).filter((node) => node.shard === id).length > 1);
}

/** Whether nothing else has the entries of some node. Memcached never has a copy. */
export function isSingle({ form, nodes }: Cache): boolean {
  if (form === Form.FormServerless || !nodes?.length) return false;
  if (form === Form.FormCluster) return true;
  const sizes = new Map<string, number>();
  for (const { shard } of nodes) sizes.set(shard, (sizes.get(shard) ?? 0) + 1);
  return [...sizes.values()].includes(1);
}

export function isOfKind(cache: Cache, kind: Kind, numbers: Numbers | undefined): boolean {
  switch (kind) {
    case Kind.KindFull:
      return isFull(numbers);
    case Kind.KindSingle:
      return isSingle(cache);
    default:
      return cache.form === Form.FormServerless;
  }
}

/** Whether a cache is one of those the user wants to see. */
export function matches(cache: Cache, { kinds, search }: Filter, numbers: Numbers | undefined): boolean {
  if (kinds?.length && !kinds.some((kind) => isOfKind(cache, kind, numbers))) return false;
  const query = search.trim().toLowerCase();
  return [cache.name, engineText(cache)].some((text) => text.toLowerCase().includes(query));
}

/** Somebody has to do something about these, such as incompatible-network or create-failed. */
const isBroken = (status: string) => /^incompatible-|-failed$/.test(status);

export const toneOf = ({ status }: Pick<Cache, "status">): "ok" | "run" | "bad" => (status === "available" ? "ok" : isBroken(status) ? "bad" : "run");

const statusKeys = ["available", "creating", "modifying", "deleting", "snapshotting", "rebooting cluster nodes", "create-failed"];

/** Names a status. Rare ones stay as AWS writes them. */
export const statusText = (status: string): string => (statusKeys.includes(status) ? t(`caches.status.${status}` as Key) : status);

/** Says since when a cache deletes entries. The numbers only go back three hours. */
export const sinceText = ({ since, earlier }: Pressure, timeText: (time: string) => string): string => t(earlier ? "caches.since.earlier" : "caches.since", { time: timeText(since) });

const policies = ["allkeys-lru", "allkeys-lfu", "allkeys-random", "volatile-lru", "volatile-lfu", "volatile-random", "volatile-ttl", "noeviction"];

/** Explains what happens when the memory is full, such as "allkeys-lru, deletes entries not used for a long time". */
export const policyText = (policy: string): string => (policies.includes(policy) ? `${policy}, ${t(`cache.policy.${policy}` as Key)}` : policy);
