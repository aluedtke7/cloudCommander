import { afterEach, expect, test, vi } from "vitest";
import { Changes } from "./changes.svelte";

afterEach(() => vi.useRealTimers());

test("looks more often after a change, even if nothing seems to have changed", () => {
  vi.useFakeTimers();
  const changes = new Changes();
  expect([changes.pause(false), changes.pause(true), changes.count]).toEqual([60_000, 10_000, 0]);
  changes.add();
  expect([changes.pause(false), changes.pause(true), changes.count]).toEqual([5_000, 5_000, 1]);
  vi.advanceTimersByTime(60_000);
  expect([changes.pause(false), changes.pause(true)]).toEqual([60_000, 10_000]);
});

test("lists look again soon after a change", () => {
  vi.useFakeTimers();
  const changes = new Changes();
  expect(changes.listPause()).toBe(300_000);
  changes.add();
  expect(changes.listPause()).toBe(20_000);
  vi.advanceTimersByTime(60_000);
  expect(changes.listPause()).toBe(300_000);
});
