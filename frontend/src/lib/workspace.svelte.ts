import { Window } from "@wailsio/runtime";
import { getContext, setContext } from "svelte";
import { Windows } from "../../bindings/github.com/aluedtke7/cloudCommander";
import { favourites } from "./favourites.svelte";
import { convert, filter, insert, move, readLayout, resize, sideBySide, viewsOf, type Layout, type Side } from "./layout";
import { Navigation, type Route } from "./navigation.svelte";
import { isRoute, resourceOf } from "./routes";

/** What is saved of a tab: its routes with their places, and the number of the active one. */
type SavedTab = { layout: Layout<Route | undefined>; active: number };
type SavedWindow = { tabs: SavedTab[]; current: number; sidebar: boolean };

/** More views in a tab would be too small, and each of them asks AWS for news. */
const mostPanes = 4;

let lastId = 0;

/** A place that shows a view: a whole tab, or a part of it. */
export class Pane {
  readonly id = ++lastId;
  readonly navigation: Navigation;
  #waiting = new Set<() => void>();

  constructor(
    readonly tab: Tab,
    route: Route | undefined,
    /** The pane that was split for this one, which then asks what to show. */
    readonly origin?: Pane,
  ) {
    this.navigation = new Navigation(route, (route) => tab.owner.open([route]));
  }

  /** Whether the user still has to choose what it shows. */
  get asking(): boolean {
    return !!this.origin && !this.navigation.current;
  }

  get visible(): boolean {
    return this.tab.owner.tab === this.tab;
  }

  /** Whether menus and the sidebar apply to it. */
  get active(): boolean {
    return this.visible && this.tab.pane === this;
  }

  /**
   * Runs something later. While nobody can see the pane, it waits, as AWS limits
   * the number of requests. The result calls it off.
   */
  after(milliseconds: number, run: () => void): () => void {
    const attempt = () => {
      this.#waiting.delete(attempt);
      if (this.visible && !document.hidden) run();
      else this.#waiting.add(attempt);
    };
    const timer = setTimeout(attempt, milliseconds);
    return () => {
      clearTimeout(timer);
      this.#waiting.delete(attempt);
    };
  }

  /** Catches up on what has waited. */
  resume() {
    for (const attempt of [...this.#waiting]) attempt();
  }
}

export class Tab {
  readonly id = ++lastId;
  layout = $state.raw<Layout<Pane>>()!;
  /** A restored tab loads nothing until the user turns to it. */
  opened = $state(false);
  #active = $state.raw<Pane>()!;

  constructor(
    readonly owner: Workspace,
    { layout, active }: SavedTab,
    /** The tab whose view was the first one here. */
    readonly source?: Tab,
  ) {
    this.layout = convert(layout, (route) => new Pane(this, route));
    this.#active = this.panes[active] ?? this.panes[0];
  }

  get panes(): Pane[] {
    return viewsOf(this.layout);
  }

  /** The pane the user works in. */
  get pane(): Pane {
    return this.#active;
  }

  get split(): boolean {
    return this.panes.length > 1;
  }

  get full(): boolean {
    return !this.takes(1);
  }

  activate(pane: Pane) {
    this.#active = pane;
  }

  /** Whether there is room for more views. */
  takes(count: number): boolean {
    return this.panes.length + count <= mostPanes;
  }

  /** Shows more views on one side of a pane. Where a route is missing, the user chooses one. */
  insert(views: Layout<Route | undefined>, side: Side, beside: Pane) {
    const added = convert(views, (route) => new Pane(this, route, beside));
    this.layout = insert(this.layout, added, side, beside);
    this.#active = viewsOf(added)[0];
  }

  /** Puts a pane on one side of another one. Without a side, both change places. */
  move(pane: Pane, side: Side | undefined, beside: Pane) {
    this.layout = move(this.layout, pane, side, beside);
  }

  close(pane: Pane) {
    if (!this.split) return;
    const index = this.panes.indexOf(pane);
    this.layout = filter(this.layout, (p) => p !== pane)!;
    if (pane === this.#active) this.#active = this.panes[Math.max(0, index - 1)];
  }

  resize(path: string, ratio: number) {
    this.layout = resize(this.layout, path, ratio);
  }

  get saved(): SavedTab {
    return { layout: convert(this.layout, (p) => p.navigation.current), active: this.panes.indexOf(this.pane) };
  }
}

/** The tabs of a window. */
export class Workspace {
  id = "";
  tabs = $state.raw<Tab[]>([]);
  sidebar = $state(true);
  searching = $state(false);
  /** The tab whose context menu is open. */
  menuTab: Tab | undefined;
  /** Where the entry leads whose context menu is open. */
  menuRoute: Route | undefined;
  #current = $state.raw<Tab>()!;

  constructor() {
    this.restore("");
  }

  /** The tab on the screen. */
  get tab(): Tab {
    return this.#current;
  }

  async load(id: string) {
    this.id = id;
    this.restore(await Windows.Tabs(id));
    document.addEventListener("visibilitychange", () => this.#resume());
  }

  get saved(): SavedWindow {
    return { tabs: this.tabs.map((t) => t.saved), current: this.tabs.indexOf(this.tab), sidebar: this.sidebar };
  }

  restore(text: string) {
    const { tabs, current, sidebar } = readWindow(text);
    this.tabs = tabs.map((tab) => new Tab(this, tab));
    this.sidebar = sidebar;
    this.select(this.tabs[current]);
  }

  select(tab: Tab) {
    this.#current = tab;
    tab.opened = true;
    this.#resume();
  }

  #resume() {
    for (const pane of this.tab.panes) pane.resume();
  }

  /** Opens a tab next to the current one. Several routes stand side by side. */
  open(routes: (Route | undefined)[]) {
    this.#add(new Tab(this, { layout: sideBySide(routes), active: 0 }), this.tab);
  }

  #add(tab: Tab, after: Tab) {
    this.tabs = this.tabs.toSpliced(this.tabs.indexOf(after) + 1, 0, tab);
    this.select(tab);
  }

  close(tab: Tab) {
    // Go remembers the last window with its tabs.
    if (this.tabs.length === 1) return void Window.Close();
    const index = this.tabs.indexOf(tab);
    this.tabs = this.tabs.filter((other) => other !== tab);
    if (tab === this.tab) this.select(this.tabs[Math.min(index, this.tabs.length - 1)]);
  }

  /**
   * Puts views next to a pane. Only a split tab changes. Any other one stays as
   * it is, and a new tab shows its view together with the others.
   */
  arrange(views: Layout<Route | undefined>, side: Side, beside: Pane) {
    const { tab } = beside;
    if (!tab.takes(viewsOf(views).length)) return;
    if (tab.split || beside.asking) {
      tab.insert(views, side, beside);
      return;
    }
    const split = new Tab(this, tab.saved, tab);
    split.insert(views, side, split.pane);
    this.#add(split, tab);
  }

  /** Splits a pane and lets the user choose what to show there. */
  split(side: Side, pane = this.tab.pane) {
    this.arrange({ view: undefined }, side, pane);
  }

  /** Closes one of several views. A tab that shows the same as its source again is no longer needed. */
  closePane(pane: Pane) {
    const { tab } = pane;
    if (!tab.split) return;
    tab.close(pane);
    const { source } = tab;
    if (tab.split || !source || !this.tabs.includes(source) || !showsSame(tab, source)) return;
    this.select(source);
    this.close(tab);
  }

  /** Moves a tab to a window of its own. */
  async detach(tab: Tab) {
    if (this.tabs.length === 1) return;
    await openTabs([tab.saved]);
    this.close(tab);
  }

  /** Carries out a command of a menu, as Go names it. */
  run(command: string) {
    const { tab, menuTab = tab, menuRoute } = this;
    const turn = (by: number) => this.select(this.tabs.at((this.tabs.indexOf(tab) + by) % this.tabs.length)!);
    const { navigation } = tab.pane;
    const { stageId } = navigation.current ?? {};
    const commands: Record<string, () => void> = {
      newTab: () => this.open([stageId ? { stageId, view: "stage" } : undefined]),
      closeTab: () => this.close(tab),
      nextTab: () => turn(1),
      previousTab: () => turn(-1),
      detachTab: () => this.detach(tab),
      closeThisTab: () => this.close(menuTab),
      detachThisTab: () => this.detach(menuTab),
      closeOtherTabs: () => {
        this.tabs = [menuTab];
        this.select(menuTab);
      },
      splitRight: () => this.split("right"),
      splitDown: () => this.split("bottom"),
      closeView: () => this.closePane(tab.pane),
      openRight: () => this.arrange({ view: menuRoute }, "right", tab.pane),
      openBelow: () => this.arrange({ view: menuRoute }, "bottom", tab.pane),
      openInTab: () => this.open([menuRoute]),
      openInWindow: () => openWindow([menuRoute]),
      toggleFavourite: () => {
        const resource = resourceOf(menuRoute);
        if (menuRoute && resource) favourites.toggle(menuRoute.stageId, resource);
      },
      sidebar: () => (this.sidebar = !this.sidebar),
      search: () => (this.searching = true),
      back: () => navigation.back(),
      forward: () => navigation.forward(),
    };
    commands[command]?.();
  }
}

function showsSame(a: Tab, b: Tab): boolean {
  return JSON.stringify(a.saved.layout) === JSON.stringify(b.saved.layout);
}

/** Opens a window with a tab that shows the routes side by side. */
export function openWindow(routes: (Route | undefined)[]): Promise<void> {
  return openTabs([{ layout: sideBySide(routes), active: 0 }]);
}

function openTabs(tabs: SavedTab[]): Promise<void> {
  return Windows.OpenWindow(JSON.stringify({ tabs, current: 0, sidebar: true } satisfies SavedWindow));
}

/** Reads what was saved, as far as it is usable. There is always a tab. */
function readWindow(text: string): SavedWindow {
  let saved: Partial<SavedWindow> | null = null;
  try {
    saved = JSON.parse(text || "null");
  } catch {
    // begins with an empty tab
  }
  const tabs = (Array.isArray(saved?.tabs) ? saved.tabs : []).flatMap((tab) => {
    const layout = readLayout(tab?.layout ?? tab, isRoute);
    if (!layout) return [];
    const last = viewsOf(layout).length - 1;
    return [{ layout, active: numberUpTo(last, tab.active) }];
  });
  if (!tabs.length) return { tabs: [{ layout: { view: undefined }, active: 0 }], current: 0, sidebar: saved?.sidebar !== false };
  return { tabs, current: numberUpTo(tabs.length - 1, saved?.current), sidebar: saved?.sidebar !== false };
}

function numberUpTo(last: number, value: unknown): number {
  return Math.min(Math.max(0, Math.trunc(Number(value)) || 0), last);
}

export const workspace = new Workspace();

const paneKey = Symbol();

export function providePane(pane: Pane) {
  setContext(paneKey, pane);
}

/** Returns the pane a component is in. */
export function usePane(): Pane {
  return getContext(paneKey);
}

/** Returns the navigation of the pane a component is in. */
export function useNavigation(): Navigation {
  return usePane().navigation;
}
