import { expect, test } from "vitest";
import { inReadingOrder, latest, lookOf, widestColumn } from "./widgets";

test("chooses how to show numbers", () => {
  expect(["timeSeries", "", "singleValue", "pie", "gauge", "table"].map((view) => lookOf({ view }))).toEqual(["chart", "chart", "numbers", "bars", "bars", "bars"]);
  expect([latest({ points: null }), latest({ points: [{ at: 1, value: 2 }, { at: 2, value: 3 }] })]).toEqual([undefined, 3]);
});

test("sorts widgets as people read them", () => {
  const widget = (x: number, y: number) => ({ x, y }) as never;
  expect(inReadingOrder([widget(12, 0), widget(0, 6), widget(0, 0)])).toEqual([widget(0, 0), widget(12, 0), widget(0, 6)]);
});

test("finds the column with the longest text", () => {
  expect(widestColumn([["2026-12-28 10:00", "/ecs/orders", "failed"], ["2026-12-28 10:01", "/ecs/orders", "failed to import the orders"]])).toBe(2);
  expect(widestColumn([["Timeout", "10"], []])).toBe(0);
  expect(widestColumn([])).toBe(-1);
});
