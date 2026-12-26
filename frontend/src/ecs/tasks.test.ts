import { expect, test } from "vitest";
import type { Filter, ServiceInfo, Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
import { endOf, matches, confirmationOf, deployedRevisions, revisionBefore, revisionsToOffer, serviceState, size, starter, taskPath } from "./tasks";

const task = (change: object = {}) =>
  ({ arn: "arn:aws:ecs:eu-central-1:111122223333:task/main/0c1d2e3f", state: "running", definition: "job:7", service: "", startedBy: "nightly", stopped: null, ...change }) as unknown as Task;
const execution = "arn:aws:states:eu-central-1:111122223333:execution:orders:7f3c1e02-1111-2222-3333-444455556666";
const origin = { execution, step: "Export" };

test("names what started a task", () => {
  expect(starter(task({ service: "api" }), origin)).toBe("api");
  expect(starter(task(), origin)).toBe("orders / 7f3c1e02");
  expect(starter(task())).toBe("nightly");
});

test("says where a task belongs", () => {
  expect(taskPath(task({ service: "api" }))).toEqual(["main", "api"]);
  expect(taskPath(task())).toEqual(["main"]);
  expect(taskPath(task(), origin)).toEqual(["orders / 7f3c1e02", "Export"]);
  expect(taskPath(task({ arn: "arn:aws:ecs:eu-central-1:111122223333:task/0c1d2e3f" }))).toEqual([]); // the old format
});

test("filters tasks", () => {
  const filter = (change: object) => ({ states: [], search: "", ...change }) as unknown as Filter;
  expect(matches(task(), filter({}))).toBe(true);
  expect(matches(task(), filter({ states: ["failed"] }))).toBe(false);
  expect(matches(task(), filter({ states: ["failed", "running"], search: " JOB " }))).toBe(true);
  expect(matches(task(), filter({ search: "0c1d" }))).toBe(true);
  expect(matches(task(), filter({ search: "orders" }))).toBe(false);
  expect(matches(task(), filter({ search: "orders" }), origin)).toBe(true);
});

test("writes sizes", () => {
  expect(size("512", "1024", "de")).toBe("0,5 vCPU / 1 GB");
  expect(size("", "2048", "en")).toBe("2 GB");
  expect(size("", "", "en")).toBe("");
});

test("judges services", () => {
  const state = (change: object) => serviceState({ rollout: "COMPLETED", desired: 2, running: 2, ...change } as unknown as ServiceInfo);
  expect([state({}), state({ rollout: "IN_PROGRESS" }), state({ rollout: "FAILED" }), state({ running: 1 }), state({ desired: 0, running: 0 })]).toEqual([
    "steady",
    "deploying",
    "deploymentFailed",
    "short",
    "idle",
  ]);
});

test("knows when all tasks have ended", () => {
  expect(endOf([task({ stopped: "2026-12-24T02:00:00Z" }), task({ stopped: "2026-12-24T03:00:00Z" })])).toEqual(new Date("2026-12-24T03:00:00Z"));
  expect(endOf([task({ stopped: "2026-12-24T02:00:00Z" }), task()])).toBeUndefined();
  expect(endOf([])).toBeUndefined();
});

test("offers all known revisions once, newest first", () => {
  expect(revisionsToOffer(["api:9", "old:30", "api:7"], ["api:10", "api:9", "api:8"])).toEqual(["api:10", "api:9", "api:8", "api:7", "old:30"]);
  expect(revisionsToOffer(["api:9"], [])).toEqual(["api:9"]);
});

test("compares the active revision with the one before it", () => {
  const before = (deployed: string[], listed: string[]) => revisionBefore(deployed[0], deployed, revisionsToOffer(deployed, listed));
  expect(before(["api:131", "api:132", "api:129"], ["api:133", "api:132", "api:131", "api:130", "api:129"])).toBe("api:129"); // after a rollback
  expect(before(["api:131"], ["api:132", "api:131", "api:130"])).toBe("api:130");
  expect(before(["api:1", "old:7"], [])).toBe("old:7");
  expect(before(["api:1"], ["api:2", "api:1"])).toBe("api:2"); // better than nothing
  expect(before(["api:1"], ["api:1"])).toBeUndefined();
});

test("lists the revisions a service has used once, the current one first", () => {
  const service = (current: string, ...used: string[]) =>
    deployedRevisions({ info: { definition: current }, deployments: used.map((definition) => ({ definition })) } as Parameters<typeof deployedRevisions>[0]);
  expect(service("api:9", "api:10", "api:9", "", "api:8")).toEqual(["api:9", "api:10", "api:8"]);
  expect(deployedRevisions({ info: { definition: "api:9" }, deployments: null } as unknown as Parameters<typeof deployedRevisions>[0])).toEqual(["api:9"]);
});

test("asks for a name that can be typed", () => {
  const arn = "arn:aws:ecs:eu-central-1:111122223333:task/main/0123456789abcdef";
  expect(confirmationOf({ arn, service: "api" } as Task)).toBe("api");
  expect(confirmationOf({ arn, service: "" } as Task)).toBe("01234567");
});
