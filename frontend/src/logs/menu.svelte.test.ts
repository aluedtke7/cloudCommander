import { expect, test, vi } from "vitest";
import { logMenu, useEntryMenu, useLogMenu } from "./menu.svelte";

vi.mock("../lib/workspace.svelte", () => ({ usePane: vi.fn() }));

test("applies to the logs the user works with", () => {
  const [left, right] = [{ visible: true, active: false }, { visible: true, active: true }];
  const [runLeft, runRight] = [vi.fn(), vi.fn()];
  const first = useLogMenu(runLeft, left);
  const second = useLogMenu(runRight, right);
  second.setJson(true);
  expect(logMenu.for("json")).toMatchObject({ json: true, run: runRight });
  second.leave();
  expect(logMenu.for("json")?.run).toBe(runLeft); // the only logs on the screen
  left.visible = false;
  expect(logMenu.for("json")).toBeUndefined();
  first.leave();
});

// Svelte builds the new view first. While it removes the old one, state has its former value.
test("applies to the logs that replace others", async () => {
  const pane = { visible: true, active: true };
  const [runOld, runNew] = [vi.fn(), vi.fn()];
  const old = useLogMenu(runOld, pane);
  let replaced = $state(false);
  const stop = $effect.root(() => {
    $effect(() => {
      // Like a component, it does not run again when the logs change.
      if (replaced) return $effect.root(() => useLogMenu(runNew, pane).leave);
    });
    $effect(() => {
      if (!replaced) return old.leave;
    });
  });
  await Promise.resolve(); // effects run
  replaced = true;
  await Promise.resolve(); // effects run
  expect(logMenu.for("json")?.run).toBe(runNew);
  stop();
  expect(logMenu.for("json")).toBeUndefined();
});

test("applies to the list of a dashboard whose entry is marked", () => {
  const pane = { visible: true, active: true };
  const [runFirst, runSecond, unmarkFirst] = [vi.fn(), vi.fn(), vi.fn()];
  const first = useEntryMenu(runFirst, () => (first.unmark(), unmarkFirst()), pane);
  const second = useEntryMenu(runSecond, () => second.unmark(), pane);
  expect(logMenu.for("json")).toBeUndefined(); // nothing is marked
  first.mark(true);
  expect(logMenu.for("json")).toMatchObject({ json: true, run: runFirst });
  second.mark(false);
  expect(unmarkFirst).toHaveBeenCalled();
  expect(logMenu.for("json")).toMatchObject({ json: false, run: runSecond });
  first.leave();
  second.leave();
  expect(logMenu.for("copy")).toBeUndefined();
});

test("leaves jumping and saving to whole logs", () => {
  const runLog = vi.fn();
  const log = useLogMenu(runLog, { visible: true, active: false });
  const list = useEntryMenu(vi.fn(), vi.fn(), { visible: true, active: true });
  list.mark(true);
  expect(logMenu.for("next")?.run).toBe(runLog);
  list.leave();
  log.leave();
});
