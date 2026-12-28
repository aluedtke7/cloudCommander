/** How the views of a tab share its area: a single view, or two parts, which may be split again. */
export type Layout<T> = { view: T } | Split<T>;
export type Split<T> = {
  direction: "right" | "down";
  /** The size of the first part, as a part of the whole. */
  ratio: number;
  first: Layout<T>;
  second: Layout<T>;
};
export type Side = "left" | "right" | "top" | "bottom";

/** A part of the tab. All values are parts of the whole, from 0 to 1. */
export type Area = { x: number; y: number; width: number; height: number };
/** The line between the parts of a split. The path leads to the split from the outside in. */
export type Divider<T> = { path: string; split: Split<T>; area: Area };

const whole: Area = { x: 0, y: 0, width: 1, height: 1 };

/** Puts views next to each other. */
export function sideBySide<T>([first, ...rest]: T[]): Layout<T> {
  if (!rest.length) return { view: first };
  return { direction: "right", ratio: 1 / (rest.length + 1), first: { view: first }, second: sideBySide(rest) };
}

export function viewsOf<T>(layout: Layout<T>): T[] {
  return "view" in layout ? [layout.view] : [...viewsOf(layout.first), ...viewsOf(layout.second)];
}

/** Turns the views into something else and keeps their places. */
export function convert<T, U>(layout: Layout<T>, change: (view: T) => U): Layout<U> {
  if ("view" in layout) return { view: change(layout.view) };
  return { ...layout, first: convert(layout.first, change), second: convert(layout.second, change) };
}

/** Splits the area of a view and puts something on one side of it. */
export function insert<T>(layout: Layout<T>, added: Layout<T>, side: Side, beside: T): Layout<T> {
  if (!("view" in layout)) {
    return { ...layout, first: insert(layout.first, added, side, beside), second: insert(layout.second, added, side, beside) };
  }
  if (layout.view !== beside) return layout;
  const direction = side === "left" || side === "right" ? "right" : "down";
  const [first, second] = side === "left" || side === "top" ? [added, layout] : [layout, added];
  return { direction, ratio: 0.5, first, second };
}

/** Keeps the views that pass. What was next to the others gets their area. */
export function filter<T>(layout: Layout<T>, keep: (view: T) => boolean): Layout<T> | undefined {
  if ("view" in layout) return keep(layout.view) ? layout : undefined;
  const [first, second] = [filter(layout.first, keep), filter(layout.second, keep)];
  return first && second ? { ...layout, first, second } : (first ?? second);
}

/** Takes a view from its place and puts it on one side of another one. Without a side, both change places. */
export function move<T>(layout: Layout<T>, moved: T, side: Side | undefined, beside: T): Layout<T> {
  if (moved === beside) return layout;
  if (!side) return convert(layout, (view) => (view === moved ? beside : view === beside ? moved : view));
  const rest = filter(layout, (view) => view !== moved);
  return rest ? insert(rest, { view: moved }, side, beside) : layout;
}

export function resize<T>(layout: Layout<T>, path: string, ratio: number): Layout<T> {
  if ("view" in layout) return layout;
  if (!path) return { ...layout, ratio };
  const part = path[0] === "1" ? "first" : "second";
  return { ...layout, [part]: resize(layout[part], path.slice(1), ratio) };
}

/** Gives an entry half of the width, and a quarter to each of the two lists on its left that lead to it. */
export function widenEntry<T>(layout: Layout<T>, outer: T, list: T, entry: T): Layout<T> {
  if ("view" in layout) return layout;
  const { direction, first, second } = layout;
  const areSideBySide = direction === "right" && "direction" in second && second.direction === "right";
  if (areSideBySide && [first, second.first, second.second].every((part, i) => "view" in part && part.view === [outer, list, entry][i])) {
    return { ...layout, ratio: 1 / 4, second: { ...second, ratio: 1 / 3 } };
  }
  return { ...layout, first: widenEntry(first, outer, list, entry), second: widenEntry(second, outer, list, entry) };
}

function partsOf<T>({ direction, ratio }: Split<T>, { x, y, width, height }: Area): [Area, Area] {
  return direction === "right"
    ? [{ x, y, width: width * ratio, height }, { x: x + width * ratio, y, width: width * (1 - ratio), height }]
    : [{ x, y, width, height: height * ratio }, { x, y: y + height * ratio, width, height: height * (1 - ratio) }];
}

export function areasOf<T>(layout: Layout<T>, area = whole): { view: T; area: Area }[] {
  if ("view" in layout) return [{ view: layout.view, area }];
  const [first, second] = partsOf(layout, area);
  return [...areasOf(layout.first, first), ...areasOf(layout.second, second)];
}

export function dividersOf<T>(layout: Layout<T>, area = whole, path = ""): Divider<T>[] {
  if ("view" in layout) return [];
  const [first, second] = partsOf(layout, area);
  return [{ path, split: layout, area }, ...dividersOf(layout.first, first, path + "1"), ...dividersOf(layout.second, second, path + "2")];
}

/** The smallest size of a view, in pixels. */
const smallest = { right: 240, down: 150 };

function smallestOf<T>(layout: Layout<T>, direction: "right" | "down"): number {
  if ("view" in layout) return smallest[direction];
  const [first, second] = [smallestOf(layout.first, direction), smallestOf(layout.second, direction)];
  return layout.direction === direction ? first + second : Math.max(first, second);
}

/** Limits the ratio of a split with the given size in pixels, so that all views stay usable. */
export function limitRatio<T>({ direction, first, second }: Split<T>, ratio: number, size: number): number {
  const [least, most] = [smallestOf(first, direction) / size, 1 - smallestOf(second, direction) / size];
  // Without enough room for both, neither gets less than its share.
  if (least > most) return least / (least + 1 - most);
  return Math.min(most, Math.max(least, ratio));
}

/** The side of an area that a point is near to. There is none in the middle, where nothing would be split. */
export function sideAt({ x, y, width, height }: Area, point: { x: number; y: number }): Side | undefined {
  const [fromLeft, fromTop] = [(point.x - x) / width, (point.y - y) / height];
  const distances: [Side, number][] = [["left", fromLeft], ["right", 1 - fromLeft], ["top", fromTop], ["bottom", 1 - fromTop]];
  const [side, distance] = distances.reduce((a, b) => (b[1] < a[1] ? b : a));
  return distance >= 0 && distance <= 1 / 3 ? side : undefined;
}

/** The half of an area on one side. */
export function halfOf({ x, y, width, height }: Area, side: Side): Area {
  return {
    x: side === "right" ? x + width / 2 : x,
    y: side === "bottom" ? y + height / 2 : y,
    width: side === "left" || side === "right" ? width / 2 : width,
    height: side === "top" || side === "bottom" ? height / 2 : height,
  };
}

/**
 * Reads a saved layout, as far as it is usable. Before the app could split a
 * tab more than once, it saved a list of views and a ratio.
 */
export function readLayout<T>(saved: unknown, isView: (view: unknown) => view is T): Layout<T> | undefined {
  const node = saved as { view?: unknown; routes?: unknown; direction?: unknown; ratio?: unknown; first?: unknown; second?: unknown } | null | undefined;
  if (!node || typeof node !== "object") return undefined;
  const ratio = Number(node.ratio) > 0 && Number(node.ratio) < 1 ? Number(node.ratio) : 0.5;
  if (Array.isArray(node.routes)) {
    const views = node.routes.filter(isView).slice(0, 2);
    return views.length ? { ...sideBySide(views), ...(views.length > 1 && { ratio }) } : undefined;
  }
  if (isView(node.view)) return { view: node.view };
  const [first, second] = [readLayout(node.first, isView), readLayout(node.second, isView)];
  return first && second ? { direction: node.direction === "down" ? "down" : "right", ratio, first, second } : (first ?? second);
}
