import { expect, test } from "vitest";
import { areaPath, linePath, stack, ticks, timeTicks, toPoints, valueAt } from "./chart";

const same = (n: number) => n;
const points = (...pairs: [number, number][]) => pairs.map(([at, value]) => ({ at: at * 1000, value }));

test("chooses round numbers for the axis", () => {
  expect(ticks(0, 0, true)).toEqual([0, 1]);
  expect(ticks(0, 2, true)).toEqual([0, 1, 2]);
  expect(ticks(0, 49, true)).toEqual([0, 20, 40, 60]);
  expect(ticks(0, 60, true)).toEqual([0, 20, 40, 60]);
  expect(ticks(0, 2318, true)).toEqual([0, 1000, 2000, 3000]);
  expect(ticks(0, 0.55, false)).toEqual([0, 0.2, 0.4, 0.6]);
  expect(ticks(-15, 20, true)).toEqual([-20, 0, 20]);
  expect(ticks(5, 5, false)).toEqual([4, 6]);
  expect(ticks(0, 0, false)[0]).toBe(0);
});

test("leaves gaps where values are missing", () => {
  const line = { points: toPoints([1, 2, null, 3, null], new Date(0).toISOString(), 1), step: 1 };
  expect(line.points).toEqual(points([0, 1], [1, 2], [3, 3]));
  expect(linePath(line, (at) => at / 1000, same)).toBe("M0.0 1.0L1.0 2.0M3.0 3.0h.01");
  expect(toPoints(null, "", 1)).toEqual([]);
});

test("stacks lines whose times differ", () => {
  const [lower, upper] = stack([{ points: points([0, 1], [1, 2]), step: 1 }, { points: points([1, 5], [2, 5]), step: 1 }]);
  expect(lower.points.map((p) => p.value)).toEqual([1, 2, 0]);
  expect(upper.points.map((p) => p.value)).toEqual([1, 7, 5]);
  expect(upper.base).toEqual(lower.points);
  expect(areaPath(points([0, 1]), points([0, 0]), same, same)).toBe("M0.0 1.0L0.0 0.0Z");
  expect(areaPath([], [], same, same)).toBe("");
});

test("finds the number for a time", () => {
  const line = { points: points([0, 1], [60, 2]), step: 60 };
  expect([-1, 0, 59_999, 60_000, 119_999, 120_000].map((at) => valueAt(line, at))).toEqual([undefined, 1, 1, 2, 2, undefined]);
});

test("chooses round times", () => {
  const hour = 3_600_000;
  expect(timeTicks(0.2 * hour, 3.2 * hour, 6, 0)).toEqual([0.5, 1, 1.5, 2, 2.5, 3].map((h) => h * hour));
  expect(timeTicks(0, 72 * hour, 4, hour)).toEqual([23, 47, 71].map((h) => h * hour));
  expect(timeTicks(0, 1000 * 24 * hour, 2, 0).length).toBeGreaterThan(1);
});
