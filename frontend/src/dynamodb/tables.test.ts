import { expect, test, vi } from "vitest";
import type { Part, Table } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
import { keysText, latestPerMinute, matches, perMinute, throttledParts, type More } from "./tables";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb", () => ({
  Kind: { KindThrottled: "throttled", KindStream: "stream", KindUnprotected: "unprotected" },
}));

const key = (name: string) => ({ name, type: "S" });
const table = (name: string, rest: Partial<Table> = {}) => ({ name, keys: { partition: [key("id")], sort: [] }, stream: "", consumers: [], ...rest }) as unknown as Table;
const all = [
  table("orders", { keys: { partition: [key("orderId")], sort: [key("createdAt")] }, stream: "arn", consumers: [{ name: "Projection" } as never] }),
  table("carts"),
  table("locks"),
  table("denied"),
];
const more: Record<string, More> = {
  orders: { numbers: { reads: null, writes: null, throttled: [null, 2] }, backup: { enabled: true, earliest: null, latest: null, error: "" } },
  locks: { backup: { enabled: false, earliest: null, latest: null, error: "" } },
  denied: { backup: { enabled: false, earliest: null, latest: null, error: "denied" } },
};

test("filters tables", () => {
  const found = (kinds: string[], search = "") => all.filter((t) => matches(t, { kinds: kinds as never, search }, more[t.name] ?? {})).map((t) => t.name);
  expect(found([])).toHaveLength(4);
  expect(found(["throttled"])).toEqual(["orders"]);
  expect(found(["unprotected"])).toEqual(["locks"]); // not where it is unknown
  expect(found(["stream", "unprotected"])).toEqual(["orders", "locks"]);
  expect(found([], " CREATEDAT")).toEqual(["orders"]);
  expect(found([], "projection")).toEqual(["orders"]);
});

test("writes usage per minute", () => {
  expect(perMinute([300, null, 0], 300)).toEqual([60, null, 0]);
  expect(latestPerMinute([300, 600, null], 300)).toBe(120);
  expect(latestPerMinute([300, null, null, null], 300)).toBe(0); // long ago
  expect([latestPerMinute(null, 300), latestPerMinute([], 300)]).toEqual([0, 0]);
});

test("names keys", () => {
  expect(keysText({ partition: [key("region"), key("customer")], sort: [key("day")] })).toBe("region, customer, day");
  expect(keysText({ partition: null, sort: null })).toBe("");
});

test("finds what was throttled", () => {
  const part = (index: string, readThrottles: number | null, writeThrottles: number | null) => ({ index, readThrottles, writeThrottles, reads: 1, writes: 1 }) as Part;
  expect(throttledParts([part("", 1, null), part("by-customer", 0, 38)])).toEqual([
    { index: "by-customer", access: "writes", count: 38 },
    { index: "", access: "reads", count: 1 },
  ]);
  expect(throttledParts(undefined)).toEqual([]);
});
