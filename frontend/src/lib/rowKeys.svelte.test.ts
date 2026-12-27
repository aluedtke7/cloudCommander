import { afterEach, expect, test, vi } from "vitest";
import { neighbour, RowCursor } from "./rowKeys.svelte";

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

test("finds the entry before and after another one", () => {
  const all = ["a", "b", "c"];
  expect([neighbour(all, "b", 1), neighbour(all, "b", -1), neighbour(all, "c", 1), neighbour(all, "a", -1)]).toEqual(["c", "a", undefined, undefined]);
  expect([neighbour(all, undefined, 1), neighbour(all, "gone", -1), neighbour([], undefined, 1)]).toEqual(["a", "c", undefined]);
});

test("loads only the entry at which the key rests", () => {
  vi.useFakeTimers();
  vi.stubGlobal("window", globalThis);
  const cursor = new RowCursor();
  const chosen: string[] = [];
  for (const id of ["a", "b", "c"]) cursor.moveTo(id, () => chosen.push(id));
  expect([cursor.pending, chosen]).toEqual(["c", []]);
  vi.runAllTimers();
  expect([cursor.pending, chosen]).toEqual(["", ["c"]]);
  cursor.moveTo("d", () => chosen.push("d"));
  cursor.stop();
  vi.runAllTimers();
  expect([cursor.pending, chosen]).toEqual(["", ["c"]]);
});
