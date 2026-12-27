import { expect, test, vi } from "vitest";
import { logMenu, useLogMenu } from "./menu.svelte";

vi.mock("../lib/workspace.svelte", () => ({ usePane: vi.fn() }));

test("applies to the logs the user works with", () => {
  const [left, right] = [{ visible: true, active: false }, { visible: true, active: true }];
  const [runLeft, runRight] = [vi.fn(), vi.fn()];
  const first = useLogMenu(runLeft, left);
  const second = useLogMenu(runRight, right);
  second.setJson(true);
  expect(logMenu.current).toMatchObject({ json: true, run: runRight });
  second.leave();
  expect(logMenu.current?.run).toBe(runLeft); // the only logs on the screen
  left.visible = false;
  expect(logMenu.current).toBeUndefined();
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
  expect(logMenu.current?.run).toBe(runNew);
  stop();
  expect(logMenu.current).toBeUndefined();
});
