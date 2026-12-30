import { expect, test, vi } from "vitest";
import type { Kind, Parameter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
import { matches, treeRows } from "./parameters";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters", () => ({ Kind: { KindSecret: "secret", KindRecent: "recent" } }));

const now = Date.parse("2026-12-30T12:00:00Z");
const parameter = (name: string, value: string | null = "", more: Partial<Parameter> = {}) =>
  ({ name, value, type: "String", number: 1, secret: false, changed: "2026-01-01T00:00:00Z", changedBy: "", ...more }) as Parameter;

const all = [
  parameter("/orders/db/host", "db.example.com", { changed: "2026-12-24T12:00:01Z" }),
  parameter("/orders/db/name", "Shop"),
  parameter("/orders/key", null, { secret: true, changed: "2026-12-23T11:59:59Z" }),
  parameter("/billing/rate", "19"),
  parameter("/orders", "a folder has the same name"),
  parameter("plain", "x"),
];
const found = (kinds: string[], search = "") => all.filter((p) => matches(p, { kinds: kinds as Kind[], search }, now)).map((p) => p.name);
const rows = (...open: string[]) =>
  treeRows(all, (folder) => open.includes(folder)).map((row) => ("folder" in row ? `${row.depth} ${row.label} ${row.count}` : `${row.depth} ${row.label}`));

test("filters parameters", () => {
  expect(found([])).toHaveLength(6);
  expect(found(["secret"])).toEqual(["/orders/key"]);
  expect(found(["recent"])).toEqual(["/orders/db/host"]);
  expect(found(["secret", "recent"])).toEqual(["/orders/db/host", "/orders/key"]);
  expect(found([], " DB/")).toEqual(["/orders/db/host", "/orders/db/name"]);
  expect(found([], "shop")).toEqual(["/orders/db/name"]);
});

test("arranges parameters in folders", () => {
  expect(rows()).toEqual(["0 /billing 1", "0 /orders 3", "0 orders", "0 plain"]);
  expect(rows("/orders")).toEqual(["0 /billing 1", "0 /orders 3", "1 db 2", "1 key", "0 orders", "0 plain"]);
  expect(rows("/orders", "/orders/db")).toEqual(["0 /billing 1", "0 /orders 3", "1 db 2", "2 host", "2 name", "1 key", "0 orders", "0 plain"]);
  expect(rows("/orders/db")).toEqual(rows());
});
