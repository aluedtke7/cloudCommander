import { expect, test, vi } from "vitest";
import type { Cache, Details, Numbers } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/elasticache";
import { buildText, engineText, isFull, isOfKind, isSingle, matches, policyText, replicatedShards, sinceText, statusText, toneOf } from "./caches";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/elasticache", () => ({
  Kind: { KindFull: "full", KindSingle: "single", KindServerless: "serverless" },
  Form: { FormGroup: "group", FormCluster: "cluster", FormServerless: "serverless" },
}));
vi.mock("../lib/preferences.svelte", () => ({ t: (key: string, values?: Record<string, string>) => [key, ...Object.values(values ?? {})].join(" ") }));
vi.mock("../lib/localized", () => ({ number: String }));

const nodes = (...shards: string[]) => shards.map((shard, i) => ({ cluster: `c-${i}`, id: "0001", shard, role: "", zone: "" }));
const cache = (name: string, rest: object = {}) => ({ arn: name, name, form: "group", engine: "valkey", version: "8.1", status: "available", shards: 1, nodes: nodes("1", "1"), ...rest }) as unknown as Cache;
const numbers = (memory: (number | null)[], pressure: object | null = null) => ({ memory, bytes: [], hitRate: [], evictions: [], pressure }) as unknown as Numbers;
const cart = cache("cart");
const pages = cache("pages", { form: "cluster", engine: "memcached", version: "1.6.22", shards: 0, nodes: nodes("", "", "") });
const pricing = cache("pricing", { form: "serverless", shards: 0, nodes: [] });

test("describes caches", () => {
  expect([cart, pages, { engine: "redis", version: "" }].map(engineText)).toEqual(["Valkey 8.1", "Memcached 1.6.22", "Redis OSS"]);
  expect([cart, pages, pricing, cache("one", { shards: 2, nodes: nodes("1") })].map(buildText)).toEqual(["caches.shard, caches.nodes 2", "caches.nodes 3", "Serverless", "caches.shards 2, caches.node"]);
  expect([policyText("allkeys-lru"), policyText("new-one")]).toEqual(["allkeys-lru, cache.policy.allkeys-lru", "new-one"]);
  expect([statusText("rebooting cluster nodes"), statusText("odd")]).toEqual(["caches.status.rebooting cluster nodes", "odd"]);
  expect(["available", "modifying", "create-failed", "incompatible-network"].map((status) => toneOf({ status }))).toEqual(["ok", "run", "bad", "bad"]);
  const time = (at: string) => at;
  expect([false, true].map((earlier) => sinceText({ since: "13:10", earlier, before: null, after: null }, time))).toEqual(["caches.since 13:10", "caches.since.earlier 13:10"]);
});

test("knows when a cache is full", () => {
  expect([numbers([95, 89]), numbers([10, 90]), numbers([null, null]), numbers([10], { since: "" }), undefined].map(isFull)).toEqual([false, true, false, true, false]);
});

test("knows when nothing else has the entries", () => {
  const caches = [cart, pages, pricing, cache("half", { nodes: nodes("1", "1", "2") }), cache("new", { nodes: [] }), cache("alone", { form: "cluster", nodes: nodes("") })];
  expect(caches.map(isSingle)).toEqual([false, true, false, true, false, true]);
});

test("filters by kind and text", () => {
  const filter = (kinds: string[], search = "") => ({ kinds: kinds as never, search });
  expect([cart, pages, pricing].filter((c) => matches(c, filter(["single", "serverless"]), undefined))).toEqual([pages, pricing]);
  expect(matches(cart, filter(["full"]), numbers([99]))).toBe(true);
  expect([cart, pages].filter((c) => matches(c, filter([], " MEMC"), undefined))).toEqual([pages]);
  expect(isOfKind(pricing, "serverless" as never, undefined)).toBe(true);
});

test("only offers shards in which a replica can take over", () => {
  const shards = ["1", "2"].map((id) => ({ id, slots: "", status: "available" }));
  const ids = (details: object) => replicatedShards(details as Details).map((shard) => shard.id);
  expect(ids({ cache: cache("half", { nodes: nodes("1", "1", "2") }), shards, failover: true })).toEqual(["1"]);
  expect(ids({ cache: cart, shards, failover: false })).toEqual([]);
  expect(ids({ cache: pricing, shards: null, failover: true })).toEqual([]);
});
