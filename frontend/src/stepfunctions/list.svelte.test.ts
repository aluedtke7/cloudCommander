import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { executionList, ExecutionList, forgetList } from "./list.svelte";

const service = vi.hoisted(() => ({
  Filter: vi.fn(),
  SaveFilter: vi.fn(() => Promise.resolve()),
  Executions: vi.fn(),
  Tasks: vi.fn(),
}));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions", () => ({
  Service: service,
  Presence: { PresenceAny: "all", PresenceWith: "with", PresenceWithout: "without" },
}));
vi.mock("../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types", () => ({
  ExecutionStatus: { $zero: "", ExecutionStatusRunning: "RUNNING" },
}));

const cancellable = <T>(value: T) => Object.assign(Promise.resolve(value), { cancel: () => {} });
const execution = (name: string, minutesAgo: number, status: string) => ({
  arn: name,
  name,
  status,
  started: new Date(Date.now() - minutesAgo * 60_000).toISOString(),
  redrives: 0,
});
const page = (executions: object[], next = "") => cancellable({ executions, next });
const names = (list: ExecutionList) => list.visible.map((e) => `${e.name} ${e.status}`);
let list: ExecutionList;

const pane = {
  after(milliseconds: number, run: () => void) {
    const timer = setTimeout(run, milliseconds);
    return () => clearTimeout(timer);
  },
};

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("document", { hidden: false });
  vi.stubGlobal("window", globalThis);
  vi.clearAllMocks();
  service.Filter.mockReturnValue(cancellable({ statuses: [], hours: 24, tasks: "all", subs: "all", search: "" }));
  list = new ExecutionList("dev", "machine");
});
afterEach(() => {
  list.stop();
  vi.useRealTimers();
});

test("loads all pages and looks again while something runs", async () => {
  service.Executions.mockReturnValueOnce(page([execution("c", 1, "RUNNING")], "2")).mockReturnValueOnce(
    page([execution("b", 2, "FAILED"), execution("a", 3, "SUCCEEDED")]),
  );
  const loading = list.start(pane);
  await Promise.resolve();
  expect(list.incomplete).toBe(true);
  await loading;
  expect(names(list)).toEqual(["c RUNNING", "b FAILED", "a SUCCEEDED"]);
  expect(list.incomplete).toBe(false);

  service.Executions.mockReturnValue(page([execution("d", 0, "SUCCEEDED"), execution("c", 1, "SUCCEEDED")], "2"));
  await vi.advanceTimersByTimeAsync(10_000);
  expect(names(list)).toEqual(["d SUCCEEDED", "c SUCCEEDED", "b FAILED", "a SUCCEEDED"]);
  expect(service.Executions).toHaveBeenCalledTimes(3);
  await vi.advanceTimersByTimeAsync(50_000);
  expect(service.Executions).toHaveBeenCalledTimes(3);
  await vi.advanceTimersByTimeAsync(10_000);
  expect(service.Executions).toHaveBeenCalledTimes(4);
});

test("drops executions that no longer have the chosen status", async () => {
  service.Filter.mockReturnValue(cancellable({ statuses: ["RUNNING"], hours: 24, tasks: "all", subs: "all", search: "" }));
  service.Executions.mockReturnValueOnce(page([execution("b", 1, "RUNNING"), execution("a", 2, "RUNNING")]));
  await list.start(pane);
  service.Executions.mockReturnValueOnce(page([execution("b", 1, "RUNNING")]));
  const refreshing = list.refresh();
  expect([list.loading, list.incomplete]).toEqual([true, false]);
  await refreshing;
  expect(names(list)).toEqual(["b RUNNING"]);
});

test("does nothing after it was stopped", async () => {
  const started = list.start(pane);
  list.stop();
  await started;
  await vi.advanceTimersByTimeAsync(120_000);
  expect(service.Executions).not.toHaveBeenCalled();
});

test("saves only the last filter", async () => {
  service.Executions.mockReturnValue(page([]));
  await list.start(pane);
  for (const search of ["n", "ni", "nightly"]) list.setFilter({ search });
  await vi.advanceTimersByTimeAsync(1000);
  expect(service.SaveFilter).toHaveBeenCalledTimes(1);
  expect(service.SaveFilter).toHaveBeenCalledWith("dev", "machine", expect.objectContaining({ search: "nightly" }));
  expect(service.Executions).toHaveBeenCalledTimes(1);
});

test("the ECS filter waits until the tasks are known", async () => {
  service.Filter.mockReturnValue(cancellable({ statuses: [], hours: 24, tasks: "with", subs: "all", search: "" }));
  service.Executions.mockReturnValue(page([execution("b", 1, "SUCCEEDED"), execution("a", 2, "SUCCEEDED")]));
  let answer = (_: object) => {};
  service.Tasks.mockImplementation((_: string, e: { name: string }) =>
    e.name === "a"
      ? cancellable({ steps: [], total: 0, approximate: false })
      : Object.assign(new Promise((resolve) => (answer = resolve)), { cancel: () => {} }),
  );
  await list.start(pane);
  await vi.advanceTimersByTimeAsync(0);
  expect([names(list), list.unchecked]).toEqual([[], 1]);
  answer({ steps: [{ step: "s", counts: { running: 0 } }], total: 1, approximate: false });
  await vi.advanceTimersByTimeAsync(0);
  expect([names(list), list.unchecked]).toEqual([["b SUCCEEDED"], 0]);
});

// The list outlives the view that has created it, for the way back.
test("still follows the filter in a second view", async () => {
  service.Executions.mockReturnValue(page([execution("b", 1, "FAILED"), execution("a", 2, "SUCCEEDED")]));
  let rows: string[] = [];
  const view = () =>
    $effect.root(() => {
      list ??= new ExecutionList("dev", "machine");
      $effect(() => {
        rows = names(list);
      });
    });
  list = undefined!;
  const close = view();
  await list.start(pane);
  await vi.advanceTimersByTimeAsync(0);
  list.stop();
  close();

  view();
  await list.start(pane);
  list.setFilter({ search: "a" });
  await vi.advanceTimersByTimeAsync(0);
  expect(rows).toEqual(["a SUCCEEDED"]);
});

test("leaves a period in the past alone once everything has ended", async () => {
  const [from, to] = [90, 30].map((minutes) => new Date(Date.now() - minutes * 60_000).toISOString());
  service.Filter.mockReturnValue(cancellable({ statuses: [], hours: 24, from, to, tasks: "all", subs: "all", search: "" }));
  service.Executions.mockReturnValueOnce(page([], "2")).mockReturnValueOnce(page([execution("a", 60, "SUCCEEDED")]));
  await list.start(pane);
  expect(names(list)).toEqual(["a SUCCEEDED"]);
  expect(service.Executions.mock.calls[0].slice(3, 4)).toEqual([from]);
  await vi.advanceTimersByTimeAsync(600_000);
  list.stop();
  await list.start(pane);
  expect(service.Executions).toHaveBeenCalledTimes(2);
});

test("shows only executions with sub-executions", async () => {
  service.Executions.mockReturnValue(page([execution("both", 1, "SUCCEEDED"), execution("tasks", 2, "SUCCEEDED"), execution("subs", 3, "SUCCEEDED")]));
  const totals: Record<string, [number, number]> = { both: [2, 1], tasks: [1, 0], subs: [0, 3] };
  service.Tasks.mockImplementation((_: string, e: { name: string }) =>
    cancellable({ steps: [], executions: [], total: totals[e.name][0], executionTotal: totals[e.name][1] }),
  );
  await list.start(pane);
  expect(service.Tasks).not.toHaveBeenCalled();
  const filtered = async (filter: object) => {
    await list.setFilter(filter);
    await vi.advanceTimersByTimeAsync(0);
    return list.visible.map((e) => e.name);
  };
  expect(await filtered({ subs: "with" })).toEqual(["both", "subs"]);
  expect(await filtered({ tasks: "without" })).toEqual(["subs"]);
  expect(await filtered({ subs: "without", tasks: "all" })).toEqual(["tasks"]);
  expect(service.Tasks).toHaveBeenCalledTimes(3);
  expect(service.Executions).toHaveBeenCalledTimes(1);
});

test("keeps a list for the way back, unless it is out of date", () => {
  const first = executionList("dev", "m");
  expect(executionList("dev", "m")).not.toBe(first); // two views at the same time
  const second = executionList("dev", "n");
  second.stop();
  expect(executionList("dev", "n")).toBe(second);
  second.stop();
  forgetList("dev", "n");
  expect(executionList("dev", "n")).not.toBe(second);
});
