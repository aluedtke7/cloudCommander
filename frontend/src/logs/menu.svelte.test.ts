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
