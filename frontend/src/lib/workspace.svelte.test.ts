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
  expect(w.saved).toEqual({ tabs: [{ layout: { view: { stageId: "dev", view: "clusters" } }, active: 0 }], current: 0, sidebar: true, folded: [] });
});

test("moves a tab to a gap between the others", () => {
  const w = new Workspace();
  const moved = (from: number, gap: number) => {
    w.restore(JSON.stringify({ tabs: ["a", "b", "c"].map((id) => ({ routes: [machines(id)] })), current: 1 }));
    w.moveTab(w.tabs[from], gap);
    expect(w.tab.pane.navigation.current?.stageId).toBe("b");
    return stagesOf(w).join("");
  };
  expect([moved(0, 2), moved(0, 3), moved(2, 0), moved(1, 0)]).toEqual(["bac", "bca", "cab", "bac"]);
  expect([moved(1, 1), moved(1, 2)]).toEqual(["abc", "abc"]);
  const [closed] = w.tabs;
  w.close(closed);
  w.moveTab(closed, 1);
  expect(stagesOf(w)).toEqual(["b", "c"]);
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

const executions: Route = { stageId: "dev", view: "executions", stateMachine: "m" };
const execution = (id: string): Route => ({ stageId: "dev", view: "execution", execution: id });

test("a pane follows the list next to it", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(executions);
  const [source] = w.tabs;
  w.openFollower(execution("1"), source.pane);
  const [list, detail] = w.tab.panes;
  expect([source.pane.follower, list.follower, w.tab.pane]).toEqual([undefined, detail, detail]);
  detail.navigation.replace(execution("2"));
  expect([detail.navigation.current, detail.navigation.canGoBack]).toEqual([execution("2"), false]);

  detail.navigation.go(machines("dev"));
  expect(list.follower).toBeUndefined();
  detail.navigation.back();
  expect(list.follower).toBe(detail);
  w.tab.move(detail, "left", list);
  expect(list.follower).toBe(detail);
  w.closePane(detail);
  expect([list.follower, w.tab]).toEqual([undefined, source]);
});

test("remembers which lists of the sidebar are closed", () => {
  const w = new Workspace();
  w.toggleFolded("dev|ecs");
  w.toggleFolded("prod|ecs");
  w.toggleFolded("dev|ecs");
  const again = new Workspace();
  again.restore(JSON.stringify(w.saved));
  expect(again.folded).toEqual(["prod|ecs"]);
  again.restore(JSON.stringify({ folded: [7, "dev|ecs"] }));
  expect(again.folded).toEqual(["dev|ecs"]);
  again.restore(JSON.stringify({ folded: "x" }));
  expect(again.folded).toEqual([]);
});

test("shows the entries of a list next to it", () => {
  const service = (id: string): Route => ({ stageId: "dev", view: "service", cluster: "c", service: id });
  const w = new Workspace();
  w.tab.pane.navigation.go({ stageId: "dev", view: "cluster", cluster: "c" });
  w.showBeside(service("1"), w.tab.pane);
  const [list, detail] = w.tab.panes;
  expect([w.tabs.length, list.follower, detail.navigation.current]).toEqual([2, detail, service("1")]);
  detail.navigation.go({ stageId: "dev", view: "revisions", cluster: "c", service: "1", deployed: [] });
  w.showBeside(service("2"), list);
  expect([w.tab.panes.length, detail.navigation.current]).toEqual([2, service("2")]);

  vi.stubGlobal("window", { event: { type: "click", metaKey: true } });
  w.showBeside(service("3"), list);
  expect([w.tabs.length, detail.navigation.current, w.tab.pane.navigation.current]).toEqual([3, service("2"), service("3")]);
});

test("the entry of every list follows it", () => {
  const lists: [Route, Route][] = [
    [machines("dev"), executions],
    [executions, execution("1")],
    [{ stageId: "dev", view: "clusters" }, { stageId: "dev", view: "cluster", cluster: "c" }],
    [{ stageId: "dev", view: "dashboards" }, { stageId: "dev", view: "dashboard", dashboard: "d" }],
    [{ stageId: "dev", view: "logGroups" }, { stageId: "dev", view: "logGroup", group: "g" }],
    [{ stageId: "dev", view: "cluster", cluster: "c" }, { stageId: "dev", view: "service", cluster: "c", service: "s" }],
    [{ stageId: "dev", view: "taskDefinitions" }, { stageId: "dev", view: "taskDefinition", family: "f" }],
    [{ stageId: "dev", view: "functions" }, { stageId: "dev", view: "function", function: "f" }],
    [{ stageId: "dev", view: "repositories" }, { stageId: "dev", view: "repository", repository: "r" }],
    [{ stageId: "dev", view: "instances" }, { stageId: "dev", view: "instance", instance: "i", name: "n" }],
    [{ stageId: "dev", view: "queues" }, { stageId: "dev", view: "queue", queue: "q" }],
    [{ stageId: "dev", view: "topics" }, { stageId: "dev", view: "topic", topic: "arn" }],
    [{ stageId: "dev", view: "apis" }, { stageId: "dev", view: "api", api: "a", kind: "REST", name: "n", apiStage: "live" }],
    [{ stageId: "dev", view: "tables" }, { stageId: "dev", view: "table", table: "t" }],
    [{ stageId: "dev", view: "caches" }, { stageId: "dev", view: "cache", cache: "c" }],
    [{ stageId: "dev", view: "databases" }, { stageId: "dev", view: "database", database: "d" }],
    [{ stageId: "dev", view: "secrets" }, { stageId: "dev", view: "secret", secret: "arn" }],
    [{ stageId: "dev", view: "parameters" }, { stageId: "dev", view: "parameter", parameter: "/p" }],
  ];
  for (const [list, entry] of lists) {
    const w = new Workspace();
    w.tab.pane.navigation.go(list);
    w.showBeside(entry, w.tab.pane);
    expect(w.tab.panes[0].follower?.navigation.current).toEqual(entry);
  }
});

test("another entry takes the place of what was next to the old one", () => {
  const other: Route = { stageId: "dev", view: "executions", stateMachine: "other" };
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  w.showBeside(executions, w.tab.pane);
  const [list, middle] = w.tab.panes;
  w.showBeside(execution("1"), middle);
  expect(w.tab.layout).toMatchObject({ ratio: 1 / 4, second: { ratio: 1 / 3 } });
  w.showBeside(executions, list); // the same one again
  expect(w.tab.panes.map((p) => p.navigation.current)).toEqual([machines("dev"), executions, execution("1")]);
  w.showBeside(other, list);
  expect(w.tab.panes.map((p) => p.navigation.current)).toEqual([machines("dev"), other]);
});

test("a list does not follow itself", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(executions);
  w.showBeside(execution("1"), w.tab.pane);
  const [list, detail] = w.tab.panes;
  detail.navigation.go(executions);
  expect(list.follower).toBeUndefined();
});

test("shows an entry in place of the list if there is no room", () => {
  const w = new Workspace();
  for (let i = 0; i < 3; i++) w.run("splitRight");
  const { pane } = w.tab;
  w.showBeside(execution("1"), pane);
  expect([w.tab.panes.length, pane.navigation.current]).toEqual([4, execution("1")]);
});

test("restores which pane follows another one", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(executions);
  w.openFollower(execution("1"), w.tab.pane);
  w.split("left", w.tab.panes[0]); // shows nothing yet, so it is not saved
  w.tab.activate(w.tab.panes[2]);
  const again = new Workspace();
  again.restore(JSON.stringify(w.saved));
  const [list, detail] = again.tab.panes;
  expect([again.tab.panes.length, list.follower, again.tab.pane]).toEqual([2, detail, detail]);

  const { layout } = again.tab.saved;
  for (const links of [7, [[0, 5]], [[0]], [[1, 1]], ["x"]]) {
    again.restore(JSON.stringify({ tabs: [{ layout, links }] }));
    expect(again.tab.panes[0].follower).toBeUndefined();
  }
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

test("opens an entry of the sidebar in a new tab", () => {
  const w = new Workspace();
  w.openEntry(machines("dev")); // the tab shows nothing yet
  expect(stagesOf(w)).toEqual(["dev"]);
  w.openEntry(machines("prod"));
  expect([stagesOf(w), w.tab]).toEqual([["dev", "prod"], w.tabs[1]]);
  expect(w.tabs[0].pane.navigation.current).toEqual(machines("dev"));
});

test("shows an entry of the sidebar in a new tab that is still unused", () => {
  const w = new Workspace();
  w.openEntry(machines("dev"));
  w.run("newTab");
  w.openEntry(machines("dev")); // the user wants it here, although another tab shows it
  expect(w.tabs.map((t) => t.pane.navigation.current)).toEqual([machines("dev"), machines("dev")]);
  w.run("back"); // the way forward must not get lost
  w.openEntry(machines("prod"));
  expect(stagesOf(w)).toEqual(["dev", "dev", "prod"]);
});

test("turns to the tab that shows an entry of the sidebar already", () => {
  const instance = (name: string): Route => ({ stageId: "dev", view: "instance", instance: "i", name });
  const w = new Workspace();
  w.open([instance("old")]);
  w.open([machines("prod")]);
  w.openEntry(instance("new"));
  expect([w.tabs.length, w.tab]).toEqual([3, w.tabs[1]]);
  w.openEntry({ ...instance("new"), stageId: "prod" }); // the same name in another stage
  expect(w.tabs).toHaveLength(4);

  w.open([machines("test")]);
  w.open([machines("test")]);
  const { tab } = w;
  w.openEntry(machines("test"));
  expect([w.tabs.length, w.tab]).toEqual([6, tab]);
  vi.stubGlobal("window", { event: { type: "click", metaKey: true } });
  w.openEntry(machines("test"));
  expect(w.tabs).toHaveLength(7);
});

test("leaves split tabs alone when an entry of the sidebar is opened", () => {
  const w = new Workspace();
  w.open([machines("dev"), machines("prod")]);
  w.openEntry(machines("dev"));
  expect(stagesOf(w)).toEqual(["", "dev+prod", "dev"]);
  w.run("splitRight");
  w.openEntry(machines("test")); // the new view asks what to show
  expect(stagesOf(w)).toEqual(["", "dev+prod", "dev", "dev+test"]);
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

test("names a split tab, and restores the name", () => {
  const w = new Workspace();
  w.open([machines("dev"), machines("prod")]);
  w.run("renameTab");
  w.finishRenaming("  Orders ");
  expect([w.tab.name, w.renaming]).toEqual(["Orders", undefined]);
  const again = new Workspace();
  again.restore(JSON.stringify(w.saved));
  expect(again.tab.name).toBe("Orders");
  w.menuTab = w.tab;
  w.run("renameThisTab");
  w.finishRenaming(" ");
  expect([w.tab.name, "name" in w.tab.saved]).toEqual(["", false]);
});

test("a tab with a single view has no name", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  w.run("renameTab");
  expect(w.renaming).toBeUndefined();
  w.open([machines("dev"), machines("prod")]);
  w.tab.name = "Orders";
  w.run("renameTab");
  w.closePane(w.tab.panes[1]);
  expect([w.tab.name, w.renaming]).toEqual(["", undefined]);
  w.restore(JSON.stringify({ tabs: [{ name: "x", layout: { view: machines("dev") } }] }));
  expect(w.tab.name).toBe("");
});

const lambda = (id: string): Route => ({ stageId: "dev", view: "function", function: id });
const functions: Route = { stageId: "dev", view: "functions" };
const shownIn = (w: Workspace, tab = w.tab) => tab.panes.map((p) => p.navigation.current);

/** A frozen tab with a list and one of its entries, and an empty one before it. */
function withFrozenTab() {
  const w = new Workspace();
  w.open([functions]);
  w.showBeside(lambda("1"), w.tab.pane);
  w.close(w.tabs[1]);
  w.run("freezeTab");
  return { w, frozen: w.tab };
}

test("a frozen tab returns to its state once the user has left it", () => {
  const { w, frozen } = withFrozenTab();
  const [list, detail] = frozen.panes;
  w.showBeside(lambda("2"), list);
  frozen.resize("", 0.3);
  expect([w.tab, shownIn(w)]).toEqual([frozen, [functions, lambda("2")]]);
  expect(viewsOf(frozen.saved.layout)).toEqual([functions, lambda("1")]);

  w.select(w.tabs[0]);
  expect([shownIn(w, frozen), frozen.opened]).toEqual([[functions, lambda("1")], false]);
  expect(frozen.layout).toMatchObject({ ratio: 0.5 });
  w.select(frozen);
  expect([frozen.opened, frozen.panes[0].follower, frozen.pane]).toEqual([true, frozen.panes[1], frozen.panes[1]]);
  expect(frozen.panes[1]).not.toBe(detail);

  const { panes } = frozen;
  frozen.resize("", 0.3);
  w.select(w.tabs[0]); // the entries are the same, so nothing has to load again
  expect([frozen.panes[0] === panes[0], frozen.panes[1] === panes[1], frozen.opened]).toEqual([true, true, true]);
  expect(frozen.layout).toMatchObject({ ratio: 0.5 });
});

test("a frozen tab cannot be closed", async () => {
  const { w, frozen } = withFrozenTab();
  w.run("closeTab");
  expect(w.tab).toBe(frozen);
  w.menuTab = w.tabs[0];
  w.run("closeOtherTabs");
  expect(w.tabs).toHaveLength(2);
  w.close(w.tabs[0]);
  w.run("closeTab");
  expect([w.tabs, mock.Close.mock.calls.length]).toEqual([[frozen], 0]);

  w.open([machines("prod")]);
  await w.detach(frozen); // it only moves
  expect(JSON.parse(mock.OpenWindow.mock.calls[0][0]).tabs[0]).toEqual(frozen.saved);
  expect(w.tabs).not.toContain(frozen);
});

test("the views of a frozen tab stay together", () => {
  const { w, frozen } = withFrozenTab();
  const [list, detail] = frozen.panes;
  w.tab.name = "Orders";
  w.closePane(detail);
  expect(frozen.panes).toEqual([list, detail]);

  w.showBeside(lambda("2"), list);
  w.split("left", list);
  expect([shownIn(w), shownIn(w, frozen)]).toEqual([
    [undefined, functions, lambda("2")],
    [functions, lambda("1")],
  ]);
  expect([w.tab.frozen, w.tab.name, w.tab.panes[1].follower]).toEqual([false, "", w.tab.panes[2]]);

  w.select(frozen);
  w.split("right");
  w.run("closeView"); // the new tab shows the same as the frozen one again
  expect([w.tab, w.tabs.length]).toEqual([frozen, 3]);
});

test("an entry of a frozen list keeps the view next to it", () => {
  const other: Route = { stageId: "dev", view: "executions", stateMachine: "other" };
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  w.showBeside(executions, w.tab.pane);
  w.showBeside(execution("1"), w.tab.panes[1]);
  w.run("freezeTab");
  w.showBeside(other, w.tab.panes[0]);
  expect(shownIn(w)).toEqual([machines("dev"), other, execution("1")]);
  w.showBeside(execution("2"), w.tab.panes[1]);
  expect(shownIn(w)).toEqual([machines("dev"), other, execution("2")]);
});

test("restores a frozen tab as it was frozen", () => {
  const { w, frozen } = withFrozenTab();
  w.showBeside(lambda("2"), frozen.panes[0]);
  const again = new Workspace();
  again.restore(JSON.stringify(w.saved));
  expect([shownIn(again), again.tab.frozen, again.tab.saved]).toEqual([[functions, lambda("1")], true, frozen.saved]);

  const overview = new Workspace();
  overview.run("freezeTab");
  again.restore(JSON.stringify(overview.saved));
  expect([again.tab.frozen, shownIn(again)]).toEqual([true, [undefined]]);
});

test("a tab that is no longer frozen keeps what it shows", () => {
  const { w, frozen } = withFrozenTab();
  w.showBeside(lambda("2"), frozen.panes[0]);
  w.menuTab = frozen;
  w.run("freezeThisTab");
  w.select(w.tabs[0]);
  expect([frozen.frozen, shownIn(w, frozen)]).toEqual([false, [functions, lambda("2")]]);
  w.close(frozen);
  expect(w.tabs).not.toContain(frozen);
});

test("freezes no views that show nothing yet", () => {
  const w = new Workspace();
  w.open([machines("dev"), machines("prod")]);
  w.run("splitRight");
  w.run("freezeTab");
  expect(shownIn(w)).toEqual([machines("dev"), machines("prod")]);
});

test("an entry of the sidebar does not replace a frozen overview", () => {
  const w = new Workspace();
  w.run("freezeTab");
  w.openEntry(machines("dev"));
  expect(stagesOf(w)).toEqual(["", "dev"]);
});

test("freezing ends the renaming of a tab that is no longer split", () => {
  const w = new Workspace();
  w.tab.pane.navigation.go(machines("dev"));
  w.run("splitRight");
  w.run("renameTab");
  w.run("freezeTab");
  expect([w.tab.split, w.renaming]).toEqual([false, undefined]);
});
