import { expect, test, vi } from "vitest";
import { findResources, highlight, readExecutionId, type Found } from "./search";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({
  Kind: { StateMachine: "stateMachine", Cluster: "cluster", ECSService: "service", TaskDefinition: "taskDefinition", Function: "function", Repository: "repository", Instance: "instance", Queue: "queue", Dashboard: "dashboard", LogGroup: "logGroup" },
}));

const found = (stageId: string, kind: string, name: string, parent = "") =>
  ({ stageId, resource: { kind, id: `${stageId}/${name}`, name, parent } }) as Found;
const all = [
  found("dev", "stateMachine", "nightly-order-export"),
  found("dev", "service", "order-api", "arn:cluster/orders"),
  found("dev", "logGroup", "/ecs/order-api"),
  found("prod", "stateMachine", "nightly-order-export"),
  found("prod", "stateMachine", "order-reprocess"),
  found("prod", "service", "order-api", "arn:cluster/orders"),
  found("prod", "service", "order-api", "arn:cluster/tools"),
];
const rows = (query: string) =>
  findResources(all, query).map((g) => [g.service, ...g.hits.map((h) => `${h.name} ${h.places.map((p) => p.stageId).join("+")}`)]);

test("joins the same resource of several stages", () => {
  expect(rows("Order")).toEqual([
    ["stepfunctions", "order-reprocess prod", "nightly-order-export dev+prod"],
    ["ecs", "order-api dev+prod", "order-api prod"],
    ["logs", "/ecs/order-api dev"],
  ]);
  expect(rows("export night")).toEqual([["stepfunctions", "nightly-order-export dev+prod"]]);
  expect(rows(" ")).toEqual([]);
  expect(rows("nothing")).toEqual([]);
});

test("says how many more there are", () => {
  const many = Array.from({ length: 11 }, (_, i) => found("dev", "cluster", `c${i}`));
  const [group] = findResources(many, "c");
  expect([group.hits.length, group.more]).toEqual([8, 3]);
});

test("marks what matches", () => {
  expect(highlight("nightly-Order-export", "order night")).toEqual(["", "night", "ly-", "Order", "-export"]);
  expect(highlight("a.b", ".")).toEqual(["a", ".", "b"]);
  expect(highlight("abc", "")).toEqual(["abc"]);
});

test("recognises the ID of an execution", () => {
  const arn = "arn:aws:states:eu-central-1:111122223333:execution:export:run-1";
  expect(readExecutionId(` ${arn} `)).toEqual({ arn, region: "eu-central-1", account: "111122223333" });
  expect(readExecutionId("arn:aws:states:eu-central-1:111122223333:execution:export/map:run-1")).toHaveProperty("arn");
  expect(readExecutionId("7f3d4dcd-1111-2222-3333-444455556666")).toEqual({ name: "7f3d4dcd-1111-2222-3333-444455556666" });
  for (const name of ["import-1475050-1700000000000", "order-20418", "7f3d4dcd"]) expect(readExecutionId(` ${name} `)).toEqual({ name, guess: true });
  for (const text of ["order", "nightly-order-export", "run-1", "order 20418", "/ecs/order-api-2", "x1".repeat(41), "arn:aws:states:eu-central-1:111122223333:stateMachine:export"]) expect(readExecutionId(text)).toBeUndefined();
});
