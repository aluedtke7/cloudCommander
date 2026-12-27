import { flushSync } from "svelte";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { BesideList } from "./besideList.svelte";
import type { Route } from "./navigation.svelte";
import { workspace, type Pane } from "./workspace.svelte";

vi.mock("./workspace.svelte", () => ({ workspace: { showBeside: vi.fn() } }));

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("window", globalThis);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

const routeOf = (service: string): Route => ({ stageId: "dev", view: "service", cluster: "orders", service });

/** Creates a list with a, b and c, of which one is shown next to it. */
function create(pane: { follower?: object }) {
  let shown = $state("b");
  let list!: BesideList<string>;
  const stop = $effect.root(() => {
    list = new BesideList(pane as Pane, () => shown, () => ["a", "b", "c"], (id) => id, routeOf);
  });
  flushSync();
  return { list, stop, show: (id: string) => flushSync(() => (shown = id)) };
}

test("marks the next entry at once and shows it when the key rests", () => {
  const pane = { follower: {} };
  const { list, stop } = create(pane);
  list.step(1);
  expect(list.marked).toBe("c");
  expect(workspace.showBeside).not.toHaveBeenCalled();
  vi.runAllTimers();
  expect(workspace.showBeside).toHaveBeenCalledExactlyOnceWith(routeOf("c"), pane);
  stop();
});

test("goes on from the last entry after something else was shown", () => {
  const { list, stop, show } = create({ follower: {} });
  show("");
  list.step(-1);
  expect(list.marked).toBe("a");
  stop();
});

test("opens nothing while no entry is shown next to the list", () => {
  const { list, stop } = create({});
  list.step(1);
  vi.runAllTimers();
  expect(list.marked).toBe("b");
  expect(workspace.showBeside).not.toHaveBeenCalled();
  stop();
});
