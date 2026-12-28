import { expect, test } from "vitest";
import { areasOf, convert, dividersOf, filter, halfOf, insert, limitRatio, move, readLayout, resize, sideAt, sideBySide, viewsOf, widenEntry, type Layout, type Split } from "./layout";

const one: Layout<string> = { view: "a" };
/** a on the left, b above c on the right. */
const three = insert(insert(one, { view: "b" }, "right", "a"), { view: "c" }, "bottom", "b");
const isText = (view: unknown): view is string => typeof view === "string";

test("splits any view to any side", () => {
  expect(viewsOf(three)).toEqual(["a", "b", "c"]);
  expect(viewsOf(insert(three, { view: "d" }, "left", "a"))).toEqual(["d", "a", "b", "c"]);
  expect(viewsOf(insert(three, sideBySide(["d", "e"]), "top", "c"))).toEqual(["a", "b", "d", "e", "c"]);
});

test("gives every view its area", () => {
  expect(areasOf(three)).toEqual([
    { view: "a", area: { x: 0, y: 0, width: 0.5, height: 1 } },
    { view: "b", area: { x: 0.5, y: 0, width: 0.5, height: 0.5 } },
    { view: "c", area: { x: 0.5, y: 0.5, width: 0.5, height: 0.5 } },
  ]);
  expect(areasOf(sideBySide(["a", "b", "c"])).map((a) => a.area.width.toFixed(2))).toEqual(["0.33", "0.33", "0.33"]);
});

test("moves the divider its path leads to", () => {
  expect(dividersOf(three).map((d) => [d.path, d.split.direction])).toEqual([["", "right"], ["2", "down"]]);
  const resized = resize(resize(three, "2", 0.2), "", 0.7);
  expect(dividersOf(resized).map((d) => d.split.ratio)).toEqual([0.7, 0.2]);
  expect(resize(one, "2", 0.1)).toEqual(one);
});

test("gives an entry half of the width next to its two lists", () => {
  const widths = (layout: Layout<string>) => areasOf(layout).map(({ area }) => Number(area.width.toFixed(3)));
  const row = insert(sideBySide(["machines", "executions"]), { view: "execution" }, "right", "executions");
  expect(widths(widenEntry(row, "machines", "executions", "execution"))).toEqual([0.25, 0.25, 0.5]);
  const below = insert(row, { view: "other" }, "bottom", "machines");
  expect(widenEntry(below, "machines", "executions", "execution")).toEqual(below); // the user has arranged them otherwise
});

test("fills the area of a view that is gone", () => {
  expect(filter(three, (v) => v !== "b")).toEqual(sideBySide(["a", "c"]));
  expect(filter(three, (v) => v === "c")).toEqual({ view: "c" });
  expect(filter(three, () => false)).toBeUndefined();
});

test("moves a view to a side of another one", () => {
  const moved = move(three, "a", "bottom", "c");
  expect(areasOf(moved).map(({ view, area }) => [view, area.y, area.width, area.height])).toEqual([["b", 0, 1, 0.5], ["c", 0.5, 1, 0.25], ["a", 0.75, 1, 0.25]]);
  expect(viewsOf(move(three, "c", "left", "a"))).toEqual(["c", "a", "b"]);
  expect(move(three, "a", "left", "a")).toBe(three);
});

test("lets two views change places", () => {
  const resized = resize(three, "", 0.7);
  const swapped = move(resized, "a", undefined, "c");
  expect(viewsOf(swapped)).toEqual(["c", "b", "a"]);
  expect(areasOf(swapped).map((a) => a.area)).toEqual(areasOf(resized).map((a) => a.area));
});

test("keeps all views usable while a divider moves", () => {
  const split = three as Split<string>;
  expect([0.1, 0.4, 0.95].map((ratio) => limitRatio(split, ratio, 1000))).toEqual([0.24, 0.4, 0.76]);
  const row = sideBySide(["a", "b", "c"]) as Split<string>;
  expect(limitRatio(row, 0.9, 1000)).toBeCloseTo(0.52); // two views are on the right
  expect(limitRatio(row, 0.9, 300)).toBeCloseTo(1 / 3);
});

test("finds the side a pointer is near to", () => {
  const area = { x: 100, y: 50, width: 300, height: 90 };
  const at = (x: number, y: number) => sideAt(area, { x, y });
  expect([at(110, 95), at(390, 95), at(250, 55), at(250, 135)]).toEqual(["left", "right", "top", "bottom"]);
  expect([at(250, 95), at(90, 95), at(250, 160)]).toEqual([undefined, undefined, undefined]);
  expect(halfOf(area, "right")).toEqual({ x: 250, y: 50, width: 150, height: 90 });
  expect(halfOf(area, "bottom")).toEqual({ x: 100, y: 95, width: 300, height: 45 });
});

test("reads what it has saved, and leaves out what is unusable", () => {
  expect(readLayout(JSON.parse(JSON.stringify(three)), isText)).toEqual(three);
  const broken = convert(three, (v): unknown => (v === "b" ? 7 : v));
  expect(readLayout(broken, isText)).toEqual(sideBySide(["a", "c"]));
  expect(readLayout({ direction: "up", ratio: 3, first: { view: "a" }, second: { view: "b" } }, isText)).toEqual(sideBySide(["a", "b"]));
  for (const nothing of [null, 7, {}, { first: {} }, { routes: [] }]) expect(readLayout(nothing, isText)).toBeUndefined();
});

test("reads the two halves that older versions have saved", () => {
  expect(readLayout({ routes: ["a", "b"], active: 1, ratio: 0.3 }, isText)).toEqual({ ...sideBySide(["a", "b"]), ratio: 0.3 });
  expect(readLayout({ routes: [null, "b"], ratio: 0.3 }, isText)).toEqual({ view: "b" });
});
