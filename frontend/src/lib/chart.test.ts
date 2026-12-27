import { expect, test } from "vitest";
import { linePath, ticks } from "./chart";

test("chooses round numbers for the axis", () => {
  expect(ticks(0)).toEqual([0, 1]);
  expect(ticks(2)).toEqual([0, 1, 2]);
  expect(ticks(49)).toEqual([0, 20, 40, 60]);
  expect(ticks(60)).toEqual([0, 20, 40, 60]);
  expect(ticks(2318)).toEqual([0, 1000, 2000, 3000]);
});

test("leaves gaps where values are missing", () => {
  const path = linePath([1, 2, null, 3, null], (i) => i, (v) => v);
  expect(path).toBe("M0.0 1.0L1.0 2.0M3.0 3.0h.01");
});
