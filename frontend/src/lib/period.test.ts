import { expect, test } from "vitest";
import { boundsOf, endOfMinute, isCustom, rangeKey } from "./period";

const custom = { hours: 3, from: "2026-12-27T10:00:00.000Z", to: "2026-12-27T11:00:00.000Z" };
const lastHour = { hours: 1, from: null, to: null };

test("knows the bounds of a period", () => {
  expect([isCustom(custom), isCustom(lastHour)]).toEqual([true, false]);
  expect(boundsOf(custom, 0).to.toISOString()).toBe(custom.to);
  expect(boundsOf(lastHour, 3_600_000)).toEqual({ from: new Date(0), to: new Date(3_600_000) });
});

test("includes the last minute only once", () => {
  const end = endOfMinute("2026-12-27T11:00:00.000Z");
  expect(end).toBe("2026-12-27T11:00:59.999Z");
  expect(endOfMinute(end)).toBe(end);
});

test("compares periods without what else a filter has", () => {
  expect(rangeKey({ ...lastHour, search: "x" } as typeof lastHour)).toBe(rangeKey(lastHour));
  expect(rangeKey(custom)).not.toBe(rangeKey({ ...custom, from: null, to: null }));
});
