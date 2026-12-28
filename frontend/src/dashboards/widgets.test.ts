import { expect, test } from "vitest";
import { boundsOf, consoleUrl, endOfMinute, inReadingOrder, isCustom, latest, lookOf, widestColumn } from "./widgets";

test("chooses how to show numbers", () => {
  expect(["timeSeries", "", "singleValue", "pie", "gauge", "table"].map((view) => lookOf({ view }))).toEqual(["chart", "chart", "numbers", "bars", "bars", "bars"]);
  expect([latest({ points: null }), latest({ points: [{ at: 1, value: 2 }, { at: 2, value: 3 }] })]).toEqual([undefined, 3]);
});

test("knows the console of every partition", () => {
  expect(consoleUrl("eu-central-1", "a b")).toBe("https://eu-central-1.console.aws.amazon.com/cloudwatch/home?region=eu-central-1#dashboards/dashboard/a%20b");
  expect(consoleUrl("cn-north-1", "a")).toContain("https://console.amazonaws.cn/");
  expect(consoleUrl("us-gov-west-1", "a")).toContain("https://console.amazonaws-us-gov.com/");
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

test("knows the bounds of a period", () => {
  const custom = { hours: 3, from: "2026-12-27T10:00:00.000Z", to: "2026-12-27T11:00:00.000Z" };
  expect(isCustom(custom)).toBe(true);
  expect(boundsOf(custom, 0).to.toISOString()).toBe(custom.to);
  expect(endOfMinute("2026-12-27T11:00:00.000Z")).toBe("2026-12-27T11:00:59.999Z");
  expect(boundsOf({ hours: 1, from: null, to: null }, 3_600_000)).toEqual({ from: new Date(0), to: new Date(3_600_000) });
});
