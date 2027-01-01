import { expect, test } from "vitest";
import { firstTime, latestOf, totalOf } from "./history";

test("adds histories", () => {
  expect([totalOf([1, null, 2]), totalOf(null)]).toEqual([3, 0]);
  expect(firstTime([null, 0, 3, 4], "2026-12-30T12:00:00Z", 300)).toBe(Date.parse("2026-12-30T12:10:00Z"));
  expect(firstTime([null, 0], "2026-12-30T12:00:00Z", 300)).toBeUndefined();
});

test("only takes numbers of late", () => {
  expect(latestOf([1, 2, null, null])).toBe(2);
  expect(latestOf([1, null, null, null])).toBeUndefined();
  expect(latestOf([5, 0])).toBe(0);
  expect(latestOf(null)).toBeUndefined();
});
