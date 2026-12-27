import { expect, test, vi } from "vitest";
import type { Tile } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
import { distinct, isBad, isComplete, moveTile, nameOfResource, viewsOf, withAdded, withKind, withMetric } from "./tiles";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({
  Kind: { StateMachine: "stateMachine", ECSService: "service", LogGroup: "logGroup", Function: "function", Queue: "queue" },
}));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards", () => ({
  TileKind: { TileQueue: "queue", TileFunction: "function", TileService: "service", TileAlarms: "alarms", TileExecutions: "executions", TileLogs: "logs", TileWidget: "widget" },
  TileView: { ViewNumber: "number", ViewChart: "chart", ViewList: "list" },
}));

const resource = (name: string, kind = "queue", parent = "") => ({ kind, id: name, name, parent }) as never;
const tile = (more: object = {}) => ({ id: "1", kind: "queue", stages: ["dev"], resource: resource("orders"), metric: "ready", view: "number", width: 1, widget: null, ...more }) as Tile;

test("changes the kind of a tile", () => {
  expect(withKind(tile({ width: 3 }), "logs" as never)).toMatchObject({ kind: "logs", resource: null, metric: "", view: "list", width: 2, stages: ["dev"] });
  expect(withKind(tile(), "function" as never)).toMatchObject({ metric: "errors", view: "number", width: 1 });
});

test("only shows a chart if there is a history", () => {
  const cpu = tile({ kind: "service", metric: "cpu", view: "chart" });
  expect([viewsOf(cpu), viewsOf({ ...cpu, metric: "tasks" })]).toEqual([["number", "chart"], ["number"]]);
  expect([withMetric(cpu, "memory").view, withMetric(cpu, "tasks").view]).toEqual(["chart", "number"]);
});

test("knows what is missing", () => {
  expect([tile(), tile({ stages: [] }), tile({ resource: null }), tile({ kind: "alarms", resource: null }), tile({ kind: "widget", resource: null })].map(isComplete)).toEqual([true, false, false, true, true]);
});

test("moves tiles", () => {
  const tiles = ["a", "b", "c"].map((id) => tile({ id }));
  const order = (id: string, to: number) => moveTile(tiles, id, to).map((t) => t.id).join("");
  expect([order("a", 2), order("c", 0), order("b", 3), order("b", -1), order("x", 0)]).toEqual(["bca", "cab", "abc", "abc", "abc"]);
});

test("keeps tiles that were added while the user was editing", () => {
  const [a, b, c, added] = ["a", "b", "c", "added"].map((id) => tile({ id }));
  // The user has removed b and added c.
  expect(withAdded([a, c], [a, b, added], ["a", "b"]).map((t) => t.id)).toEqual(["a", "c", "added"]);
});

test("names every resource once", () => {
  expect(distinct([resource("b"), resource("A"), resource("b")]).map((r) => r.name)).toEqual(["A", "b"]);
  expect(nameOfResource(resource("api", "service", "arn:aws:ecs:eu-central-1:111122223333:cluster/orders"))).toBe("api (orders)");
  expect(nameOfResource(resource("orders"))).toBe("orders");
});

test("marks errors", () => {
  expect([isBad(tile({ kind: "function", metric: "errors" }), 1), isBad(tile({ kind: "function", metric: "errors" }), 0), isBad(tile(), 5)]).toEqual([true, false, false]);
});
