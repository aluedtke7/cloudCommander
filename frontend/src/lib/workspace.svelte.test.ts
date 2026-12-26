import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { Route } from "./navigation.svelte";
import { viewsOf } from "./layout";
import { Workspace } from "./workspace.svelte";

const mock = vi.hoisted(() => ({ Close: vi.fn(), OpenWindow: vi.fn((_: string) => Promise.resolve()), Tabs: vi.fn() }));
vi.mock("@wailsio/runtime", () => ({ Window: mock, Events: {} }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander", () => ({ Windows: mock }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({ Kind: {}, Service: {} }));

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
  w.tab.resize("", 0.3);
  w.arrange({ view: machines("test") }, "bottom", w.tab.panes[0]);
  w.tab.activate(w.tab.panes[2]);
  w.open([machines("test")]);
  w.select(w.tabs[1]);
  w.run("sidebar");
  const again = new Workspace();
  again.restore(JSON.stringify(w.saved));
  expect(again.saved).toEqual(w.saved);
  expect(stagesOf(again)).toEqual(["dev", "dev+test+prod", "test"]);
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
  expect(w.saved).toEqual({ tabs: [{ layout: { view: { stageId: "dev", view: "clusters" } }, active: 0 }], current: 0, sidebar: true });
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
  expect(viewsOf(JSON.parse(mock.OpenWindow.mock.calls[0][0]).tabs[0].layout)).toEqual([machines("prod")]);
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

test("splits into a new tab and asks what to show there", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  const [source] = w.tabs;
  w.run("splitRight");
  expect([stagesOf(w), w.tab.pane.asking]).toEqual([["dev", "dev+"], true]);
  w.tab.pane.navigation.go(machines("prod"));
  w.run("splitDown"); // this tab is split already
  w.tab.pane.navigation.go(machines("test"));
  expect([stagesOf(w), w.tab.pane.asking]).toEqual([["dev", "dev+prod+test"], false]);
  w.run("newTab");
  expect(stagesOf(w)).toEqual(["dev", "dev+prod+test", "test"]);
  expect(source.pane.navigation.current).toEqual(machines("dev"));
});

test("closes the views of a split tab", () => {
  const w = new Workspace();
  w.open([machines("dev"), machines("prod"), machines("test")]);
  const [first] = w.tab.panes;
  w.tab.activate(w.tab.panes[2]);
  w.run("closeView");
  expect([stagesOf(w)[1], w.tab.pane.navigation.current?.stageId]).toEqual(["dev+prod", "prod"]);
  w.closePane(first);
  w.run("closeView"); // the last one stays
  expect([stagesOf(w)[1], w.tab.pane.navigation.current?.stageId]).toEqual(["prod", "prod"]);
});

test("returns to the first tab if nothing was added to its view", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  const [source] = w.tabs;
  w.run("splitRight");
  w.run("closeView");
  expect([stagesOf(w), w.tab]).toEqual([["dev"], source]);
  w.run("splitRight");
  w.tab.pane.navigation.go(machines("prod"));
  w.closePane(w.tab.panes[0]);
  expect(stagesOf(w)).toEqual(["dev", "prod"]);
});

test("moves a view within its tab and keeps what it shows", () => {
  const w = new Workspace();
  w.open([machines("a"), machines("b"), machines("c")]);
  const [a, , c] = w.tab.panes;
  w.tab.activate(a);
  w.tab.move(a, "right", c);
  expect([stagesOf(w)[1], w.tab.pane, w.tab.panes[2]]).toEqual(["b+c+a", a, a]);
  expect(w.tabs).toHaveLength(2);
});

test("has four views in a tab at most", () => {
  const w = new Workspace();
  for (let i = 0; i < 5; i++) w.run("splitRight");
  expect([w.tab.panes.length, w.tab.full, w.tabs.length]).toEqual([4, true, 2]);
});

test("does not save a view that shows nothing yet", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  w.run("splitRight");
  const again = new Workspace();
  again.restore(JSON.stringify(w.saved));
  expect([stagesOf(again), again.tab.pane.navigation.current]).toEqual([["dev", "dev"], machines("dev")]);
});

test("opens the entry of a context menu elsewhere", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  w.menuRoute = machines("prod");
  w.run("openRight");
  w.run("openBelow");
  w.run("openInTab");
  expect(stagesOf(w)).toEqual(["dev", "dev+prod+prod", "prod"]);
  w.run("openInWindow");
  expect(viewsOf(JSON.parse(mock.OpenWindow.mock.calls[0][0]).tabs[0].layout)).toEqual([machines("prod")]);
});

test("puts the views of a tab next to another one and keeps both tabs", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("a"));
  w.open([machines("b"), machines("c")]);
  const [target, dragged] = w.tabs;
  w.select(target);
  w.arrange(dragged.saved.layout, "left", target.pane);
  expect([stagesOf(w), w.tab]).toEqual([["a", "b+c+a", "b+c"], w.tabs[1]]);
  w.arrange(dragged.saved.layout, "right", w.tab.pane); // five would not fit
  expect(stagesOf(w)).toEqual(["a", "b+c+a", "b+c"]);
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
