import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { graceTime, Hover, restTime } from "./hover.svelte";

let hover: Hover<string>;
let x = 0;
/** Moves the pointer to a new place on an item. */
const move = (item: string) => hover.over(item, { x: ++x, y: 0 });

beforeEach(() => {
  vi.useFakeTimers();
  hover = new Hover();
});
afterEach(() => vi.useRealTimers());

test("appears where the pointer rests", () => {
  move("a");
  vi.advanceTimersByTime(restTime - 1);
  move("a");
  vi.advanceTimersByTime(restTime - 1);
  expect(hover.shown).toBeUndefined();
  vi.advanceTimersByTime(1);
  expect(hover.shown).toEqual({ item: "a", at: { x, y: 0 } });
});

test("stays while the pointer moves over to it", () => {
  move("a");
  vi.advanceTimersByTime(restTime);
  move("b"); // on the way
  vi.advanceTimersByTime(graceTime - 1);
  hover.stay();
  vi.advanceTimersByTime(restTime);
  expect(hover.shown?.item).toBe("a");
  hover.leave();
  vi.advanceTimersByTime(graceTime);
  expect(hover.shown).toBeUndefined();
});

test("changes to another item without a long wait", () => {
  move("a");
  vi.advanceTimersByTime(restTime);
  move("b");
  vi.advanceTimersByTime(graceTime);
  expect(hover.shown?.item).toBe("b");
});

test("does not come back before the pointer has left", () => {
  move("a");
  vi.advanceTimersByTime(restTime);
  hover.dismiss("a");
  move("a");
  vi.advanceTimersByTime(restTime);
  expect(hover.shown).toBeUndefined();
  hover.leave();
  move("a");
  vi.advanceTimersByTime(restTime);
  expect(hover.shown?.item).toBe("a");
});

test("stays while text is selected in it", () => {
  move("a");
  vi.advanceTimersByTime(restTime);
  hover.stay();
  hover.hold();
  hover.leave();
  move("b");
  vi.advanceTimersByTime(restTime);
  expect(hover.shown?.item).toBe("a");
  hover.release();
  hover.leave();
  vi.advanceTimersByTime(graceTime);
  expect(hover.shown).toBeUndefined();
});

test("works again after it was closed while held", () => {
  hover.hold();
  hover.close();
  move("a");
  vi.advanceTimersByTime(restTime);
  expect(hover.shown?.item).toBe("a");
});

test("ignores content that moves below a resting pointer", () => {
  const at = { x: -1, y: -1 };
  hover.over("a", at);
  hover.close();
  hover.over("b", at);
  vi.advanceTimersByTime(restTime);
  expect(hover.shown).toBeUndefined();
});
