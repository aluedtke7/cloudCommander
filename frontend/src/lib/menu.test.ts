import { expect, test, vi } from "vitest";
import { reportView } from "./menu";

const mock = vi.hoisted(() => ({ Shows: vi.fn((_id: string, _state: object) => Promise.resolve()) }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander", () => ({ Windows: mock }));

test("reports only changes, in their order", async () => {
  const state = { tabs: 1, split: false, full: false, frozen: false, frozenTabs: 0, sidebarHidden: false, back: false, forward: false, logs: false, json: false };
  for (const tabs of [1, 1, 2, 3, 3]) reportView("main-1", { ...state, tabs });
  await new Promise((resolve) => setTimeout(resolve));
  expect(mock.Shows.mock.calls.map(([id, s]) => [id, (s as typeof state).tabs])).toEqual([["main-1", 1], ["main-1", 2], ["main-1", 3]]);
});
