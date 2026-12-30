import { afterEach, expect, test, vi } from "vitest";
import { changes, listPause } from "./changes.svelte";

afterEach(() => vi.useRealTimers());

test("lists look again soon after a change", () => {
  vi.useFakeTimers();
  expect(listPause()).toBe(300_000);
  changes.add();
  expect(listPause()).toBe(20_000);
  vi.advanceTimersByTime(60_000);
  expect(listPause()).toBe(300_000);
});
