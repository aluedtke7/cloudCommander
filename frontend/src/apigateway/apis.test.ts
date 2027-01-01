import { expect, test, vi } from "vitest";
import type { Deployment, Numbers, Route, Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway";
import { answeredAt, authorizationsOf, isOlder, isPreflight, kindName, likelyTarget, matches, routeKey, routeOfRequest, sortRows } from "./apis";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway", () => ({
  Choice: { ChoiceFailed: "failed", ChoiceREST: "rest", ChoiceHTTP: "http", ChoiceWebSocket: "websocket" },
  Kind: { REST: "REST", HTTP: "HTTP", WebSocket: "WEBSOCKET" },
  TargetKind: { TargetMock: "mock" },
}));

const stage = (name: string, kind: string, apiStage: string, addresses: string[] = []) => ({ id: name, name, kind, stage: apiStage, url: `https://${name}.execute-api.eu-central-1.amazonaws.com/${apiStage}`, addresses }) as Stage;
const all = [stage("shop", "REST", "live", ["api.example.com/shop"]), stage("admin", "HTTP", "$default"), stage("tracking", "WEBSOCKET", "live"), stage("empty", "REST", "")];
const failed = { serverErrors: [null, 2] } as Numbers;

test("filters API stages", () => {
  const found = (kinds: string[], search = "") => all.filter((s) => matches(s, { kinds: kinds as never, search }, s.name === "shop" ? failed : undefined)).map((s) => s.name);
  expect(found([])).toHaveLength(4);
  expect(found(["rest", "http"])).toEqual(["shop", "admin", "empty"]);
  expect(found(["failed"])).toEqual(["shop"]);
  expect(found(["failed", "http"])).toEqual([]);
  expect(found([], " LIVE ")).toEqual(["shop", "tracking"]);
  expect(found([], "api.example")).toEqual(["shop"]);
  expect(found([], "execute")).toEqual([]); // is in every address
  expect(found([], "https://admin.execute-api.eu-central-1.amazonaws.com/users")).toEqual(["admin"]);
});

test("names the kinds", () => {
  expect(["REST", "WEBSOCKET", "NEW"].map(kindName)).toEqual(["REST", "WebSocket", "NEW"]);
});

const route = (method: string, path: string, rest: Partial<Route> = {}) => ({ method, path, target: null, authorization: "NONE", authorizer: "", ...rest }) as Route;

test("puts failing routes first", () => {
  const row = (path: string, serverErrors: number | null) => ({ route: route("GET", path), numbers: { calls: 1, serverErrors, p95: null } });
  const rows = sortRows([row("/a", null), row("/b", 2), { route: route("GET", "/c") }, row("/d", 9), row("/e", 0)]);
  expect(rows.map((r) => r.route.path)).toEqual(["/d", "/b", "/a", "/c", "/e"]);
});

test("knows routes that are only for browsers", () => {
  const mock = { target: { kind: "mock" } as never };
  expect([route("OPTIONS", "/", mock), route("OPTIONS", "/"), route("GET", "/", mock)].map(isPreflight)).toEqual([true, false, false]);
  expect([routeKey(route("GET", "/a")), routeKey(route("", "$default"))]).toEqual(["GET /a", "$default"]);
});

test("counts how callers sign in", () => {
  const customers = { authorization: "JWT", authorizer: "customers" };
  expect(authorizationsOf([route("GET", "/"), route("GET", "/a", customers), route("GET", "/b", customers)])).toEqual([
    { ...customers, count: 2 },
    { authorization: "NONE", authorizer: "", count: 1 },
  ]);
});

test("finds the route of a call", () => {
  const routes = [route("ANY", "/a"), route("GET", "/a"), route("", "$default")];
  const find = (method: string, path: string) => routeOfRequest({ method, path }, routes);
  expect([find("GET", "/a"), find("POST", "/a"), find("", "$default"), find("GET", "/b"), find("", "")]).toEqual([routes[1], routes[0], routes[2], undefined, undefined]);
});

test("knows when a call was answered", () => {
  const call = { started: "2026-12-31T12:00:00.000Z", logged: "2026-12-31T12:00:09.000Z" };
  expect(answeredAt({ ...call, latency: 3012 })).toBe("2026-12-31T12:00:03.012Z");
  expect(answeredAt({ ...call, latency: null })).toBe(call.logged);
});

test("offers the deployment before the current one first", () => {
  const deployment = (id: string, day: number) => ({ id, description: "", created: `2026-12-${day}T12:00:00+01:00` }) as Deployment;
  const [first, second, third] = [deployment("1", 10), deployment("2", 20), deployment("3", 30)];
  expect(likelyTarget([third, first], second)).toBe(first);
  expect(likelyTarget([third, second], first)).toBe(third); // nothing is older
  expect(likelyTarget([], first)).toBeUndefined();
  expect([isOlder(first, second), isOlder(third, second), isOlder(first, first)]).toEqual([true, false, false]);
});
