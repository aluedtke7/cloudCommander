import { areasOf, halfOf, move, sideAt, viewsOf, type Area, type Layout, type Side } from "./layout";
import type { Route } from "./navigation.svelte";
import type { Description } from "./tabs";
import { workspace, type Pane, type Tab } from "./workspace.svelte";

type Point = { x: number; y: number };
/** What the user drags: the views of a tab, an entry that leads to one, or a pane that gets another place. */
export type Dragged = { description: Description } & ({ views: Layout<Route | undefined>; tab?: Tab } | { pane: Pane });
/**
 * Where it would go if the user let go of it: to a pane, whose place it takes
 * without a side, or to a gap between the tabs. The area is in pixels.
 */
type Target = { area: Area } & ({ pane: Pane; side?: Side } | { gap: number });

/** A shorter way is a click. */
const threshold = 6;
/** Milliseconds between two tabs that come into view while the user drags one along the bar. */
const scrollPause = 250;

/** Puts a tab, an entry of the sidebar or another pane next to a view, or a tab between others. */
class Drag {
  item = $state.raw<Dragged>();
  at = $state.raw<Point>({ x: 0, y: 0 });
  target = $state.raw<Target>();

  /** The user has pressed the mouse button on something, which may become a drag. */
  press(item: () => Dragged, start: PointerEvent) {
    if (start.button !== 0) return;
    const listening = new AbortController();
    const { signal } = listening;
    const end = () => {
      listening.abort();
      this.item = this.target = undefined;
    };
    window.addEventListener("pointermove", (e) => {
      if (!e.buttons) return end(); // let go outside of the window
      const moved = Math.hypot(e.clientX - start.clientX, e.clientY - start.clientY);
      if (!this.item && moved < threshold) return;
      this.item ??= item();
      this.at = { x: e.clientX, y: e.clientY };
      this.target = targetAt(this.at, this.item);
    }, { signal });
    window.addEventListener("pointerup", () => {
      if (this.item && this.target) drop(this.item, this.target);
      end();
    }, { signal });
    window.addEventListener("pointercancel", end, { signal });
    window.addEventListener("keydown", (e) => e.key === "Escape" && end(), { signal });
  }
}

function targetAt(point: Point, item: Dragged): Target | undefined {
  const under = document.elementFromPoint(point.x, point.y);
  const bar = under?.closest<HTMLElement>("[data-tabs]");
  if (bar && "tab" in item && item.tab) return gapAt(point, bar);
  const element = under?.closest<HTMLElement>("[data-pane]");
  const pane = workspace.tab.panes.find((p) => String(p.id) === element?.dataset.pane);
  if (!element || !pane) return undefined;
  const area = element.getBoundingClientRect();
  if ("pane" in item) return placeOf(item.pane, pane, sideAt(area, point), element);
  const routes = viewsOf(item.views);
  if (item.tab === workspace.tab || !routes.some(Boolean)) return undefined;
  if (pane.asking && routes.length === 1) return { pane, area };
  const side = workspace.tab.takes(routes.length) ? sideAt(area, point) : undefined;
  return side && { pane, side, area: halfOf(area, side) };
}

let lastScroll = 0;

/** The gap between the tabs that is closest to the pointer. If its neighbours are cut off, they come into view. */
function gapAt({ x }: Point, bar: HTMLElement): Target {
  const tabs = [...bar.querySelectorAll<HTMLElement>("[data-tab]")];
  const areaOf = (tab: HTMLElement) => tab.getBoundingClientRect();
  const gap = tabs.filter((tab) => areaOf(tab).x + areaOf(tab).width / 2 < x).length;
  if (performance.now() - lastScroll > scrollPause) {
    const before = areaOf(tabs[0]).x;
    for (const tab of [tabs[gap - 1], tabs[gap]]) tab?.scrollIntoView({ block: "nearest", inline: "nearest" });
    if (areaOf(tabs[0]).x !== before) lastScroll = performance.now();
  }
  const { left, right } = tabs[0].parentElement!.getBoundingClientRect();
  const { top, height } = areaOf(tabs[0]);
  const line = gap < tabs.length ? areaOf(tabs[gap]).left : areaOf(tabs[gap - 1]).right;
  return { gap, area: { x: Math.min(Math.max(line, left), right), y: top, width: 0, height } };
}

/** The place a pane would get next to another one. The others make room, so it may be larger than half of that. */
function placeOf(moved: Pane, pane: Pane, side: Side | undefined, element: HTMLElement): Target | undefined {
  if (moved === pane || moved.tab !== pane.tab) return undefined;
  const whole = element.parentElement!.getBoundingClientRect();
  const { area } = areasOf(move(pane.tab.layout, moved, side, pane)).find((a) => a.view === moved)!;
  return {
    pane,
    side,
    area: { x: whole.x + area.x * whole.width, y: whole.y + area.y * whole.height, width: area.width * whole.width, height: area.height * whole.height },
  };
}

function drop(item: Dragged, target: Target) {
  if ("gap" in target) return "tab" in item && item.tab && workspace.moveTab(item.tab, target.gap);
  const { pane, side } = target;
  if ("pane" in item) return pane.tab.move(item.pane, side, pane);
  if (side) return workspace.arrange(item.views, side, pane);
  const [route] = viewsOf(item.views);
  if (route) pane.navigation.go(route);
}

export const drag = new Drag();
