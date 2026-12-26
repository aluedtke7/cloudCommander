import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { Route } from "./navigation.svelte";
import { Workspace } from "./workspace.svelte";

const mock = vi.hoisted(() => ({ Close: vi.fn(), OpenWindow: vi.fn((_: string) => Promise.resolve()), Tabs: vi.fn() }));
vi.mock("@wailsio/runtime", () => ({ Window: mock }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander", () => ({ Windows: mock }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({ Kind: {} }));

const machines = (stageId: string): Route => ({ stageId, view: "stateMachines" });
const stagesOf = (w: Workspace) => w.tabs.map((t) => t.panes.map((p) => p.navigation.current?.stageId).join("+"));

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("window", { event: undefined });
  vi.stubGlobal("document", { hidden: false });
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

test("restores what it has saved", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  w.open([machines("dev"), machines("prod")]);
  w.tab.activate(w.tab.panes[1]);
  w.tab.ratio = 0.3;
  w.open([machines("test")]);
  w.select(w.tabs[1]);
  w.run("sidebar");
  const again = new Workspace();
  again.restore(JSON.stringify(w.saved));
  expect(again.saved).toEqual(w.saved);
  expect(stagesOf(again)).toEqual(["dev", "dev+prod", "test"]);
  expect(again.tabs.map((t) => t.opened)).toEqual([false, true, false]);
  expect(again.tab.pane.navigation.current).toEqual(machines("prod"));
});

test("begins with an empty tab if nothing usable was saved", () => {
  const w = new Workspace();
  for (const text of ["", "{", "null", "[]", '{"tabs":7}', '{"tabs":[null,{"routes":[{"view":"future","stageId":"x"}]}],"current":4}']) {
    w.restore(text);
    expect(stagesOf(w)).toEqual([""]);
  }
  w.restore('{"tabs":[{"routes":[{"stageId":"dev","view":"executions"}]},{"routes":[{"stageId":"dev","view":"clusters"}],"active":1,"ratio":9}],"current":7}');
  expect(w.saved).toEqual({ tabs: [{ routes: [{ stageId: "dev", view: "clusters" }], active: 0, ratio: 0.5 }], current: 0, sidebar: true });
});

test("closes tabs and turns to the neighbour", () => {
  const w = new Workspace();
  w.restore(JSON.stringify({ tabs: ["a", "b", "c"].map((id) => ({ routes: [machines(id)] })), current: 1 }));
  w.run("closeTab");
  expect([stagesOf(w), w.tab.pane.navigation.current?.stageId]).toEqual([["a", "c"], "c"]);
  w.run("nextTab");
  expect(w.tab).toBe(w.tabs[0]);
  w.run("previousTab");
  expect(w.tab).toBe(w.tabs[1]);
  w.menuTab = w.tabs[0];
  w.run("closeOtherTabs");
  expect(stagesOf(w)).toEqual(["a"]);
  w.run("closeTab");
  expect([stagesOf(w), mock.Close.mock.calls.length]).toEqual([["a"], 1]);
});

test("moves a tab to its own window", async () => {
  const w = new Workspace();
  w.open([machines("prod")]);
  await w.detach(w.tab);
  expect(JSON.parse(mock.OpenWindow.mock.calls[0][0]).tabs[0].routes).toEqual([machines("prod")]);
  expect(w.tabs).toHaveLength(1);
  await w.detach(w.tab);
  expect(mock.OpenWindow).toHaveBeenCalledTimes(1);
});

test("keeps the tab if the window does not open", async () => {
  const w = new Workspace();
  w.open([machines("prod")]);
  mock.OpenWindow.mockRejectedValueOnce(new Error("no"));
  await expect(w.detach(w.tab)).rejects.toThrow();
  expect(w.tabs).toHaveLength(2);
});

test("splits a tab and keeps the half the user works in", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  w.run("split");
  w.tab.pane.navigation.go(machines("prod"));
  expect(stagesOf(w)).toEqual(["dev+prod"]);
  w.run("split");
  expect(stagesOf(w)).toEqual(["prod"]);
});

test("opens a new tab for a click with ⌘", () => {
  const w = new Workspace();
  vi.stubGlobal("window", { event: { type: "click", metaKey: true } });
  w.tab.pane.navigation.go(machines("dev"));
  expect([stagesOf(w), w.tab]).toEqual([["", "dev"], w.tabs[1]]);
});

test("waits while a tab is hidden", () => {
  const w = new Workspace();
  const [first] = w.tabs;
  const run = vi.fn();
  first.pane.after(1000, run);
  w.open([undefined]);
  vi.advanceTimersByTime(5000);
  expect(run).not.toHaveBeenCalled();
  w.select(first);
  w.select(first);
  expect(run).toHaveBeenCalledTimes(1);
  const cancel = first.pane.after(1000, run);
  w.select(w.tabs[1]);
  vi.advanceTimersByTime(1000);
  cancel();
  w.select(first);
  expect(run).toHaveBeenCalledTimes(1);
});
