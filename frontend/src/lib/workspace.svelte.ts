import { Window } from "@wailsio/runtime";
import { getContext, setContext } from "svelte";
import { Windows } from "../../bindings/github.com/aluedtke7/cloudCommander";
import { favourites } from "./favourites.svelte";
import { convert, filter, insert, move, readLayout, resize, sideBySide, viewsOf, widenEntry, type Layout, type Side } from "./layout";
import { asksForTab, Navigation, type Route } from "./navigation.svelte";
import { isRoute, resourceOf, sameEntry } from "./routes";

/**
 * What a tab shows: its routes with their places, and the number of the active
 * one. The links are pairs of numbers, of a pane and its follower.
 */
type SavedViews = { layout: Layout<Route | undefined>; active: number; links?: [number, number][] };
/** What is saved of a tab. Only a split one may have a name. */
type SavedTab = SavedViews & { name?: string; frozen?: boolean };
type SavedWindow = { tabs: SavedTab[]; current: number; sidebar: boolean; folded?: string[] };

/** What a pane that follows a list may show: an entry, or what the user opens from there. */
const followingViews: (Route["view"] | undefined)[] = ["executions", "execution", "cluster", "service", "revisions", "taskDefinition", "definitionRevisions", "function", "repository", "instance", "queue", "parameter", "secret", "topic", "api", "apiRequests", "table", "items", "database", "cache", "dashboard", "logs", "logGroup"];

/** More views in a tab would be too small, and each of them asks AWS for news. */
const mostPanes = 4;

let lastId = 0;

/** A place that shows a view: a whole tab, or a part of it. */
export class Pane {
  readonly id = ++lastId;
  readonly navigation: Navigation;
  #waiting = new Set<() => void>();
  #follower = $state.raw<Pane>();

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

  /**
   * The pane that shows what the user selects in the list of this one. It no
   * longer follows once it is closed or the user shows something else there.
   */
  get follower(): Pane | undefined {
    const follower = this.#follower;
    if (!follower || !this.tab.panes.includes(follower)) return undefined;
    const view = follower.navigation.current?.view;
    // The user may have gone back to the list from the entry. No list is an entry of itself.
    return followingViews.includes(view) && view !== this.navigation.current?.view ? follower : undefined;
  }

  set follower(pane: Pane) {
    this.#follower = pane;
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
  /** What the user calls a split tab. Empty if they have not named it. */
  name = $state("");
  /** What a tab shows that the user has opened without an entry. */
  start: Route | undefined;
  #active = $state.raw<Pane>()!;
  /** What a frozen tab shows again once the user has left it. */
  #frozen = $state.raw<SavedViews>();

  constructor(
    readonly owner: Workspace,
    { name = "", frozen, ...views }: SavedTab,
    /** The tab whose view was the first one here. */
    readonly source?: Tab,
  ) {
    this.name = name;
    this.#show(views);
    if (frozen) this.#frozen = this.shown;
  }

  #show({ layout, active, links = [] }: SavedViews) {
    this.layout = convert(layout, (route) => new Pane(this, route));
    const { panes } = this;
    this.#active = panes[active] ?? panes[0];
    for (const [leader, follower] of links) panes[leader].follower = panes[follower];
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

  /** Whether the user still has to turn to an entry here. */
  get unused(): boolean {
    const { current, canGoForward } = this.pane.navigation;
    if (this.frozen) return false;
    return !current || (!this.split && current === this.start && !canGoForward);
  }

  get full(): boolean {
    return !this.takes(1);
  }

  /** Whether its views stay as they are. The user may turn to other entries, but only until they leave the tab. */
  get frozen(): boolean {
    return !!this.#frozen;
  }

  /** Keeps what the tab shows now. Views that show nothing yet would not be restored, so they go. */
  freeze() {
    for (const pane of this.panes) if (!pane.navigation.current) this.close(pane);
    this.#frozen = this.shown;
  }

  /** Lets the user change the tab again, beginning with what it shows now. */
  unfreeze() {
    this.#frozen = undefined;
  }

  /** The user turns to another tab. A frozen one gets back its views, which load once the user returns. */
  leave() {
    if (!this.#frozen) return;
    const { panes } = this;
    const { layout } = this.#frozen;
    if (JSON.stringify(viewsOf(this.shown.layout)) === JSON.stringify(viewsOf(layout))) {
      // Only the sizes may have changed, so nothing has to load again.
      let next = 0;
      this.layout = convert(layout, () => panes[next++]);
      return;
    }
    this.#show(this.#frozen);
    this.opened = false;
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
    if (!this.split) this.name = ""; // a single view has its own title
  }

  /** Makes room for an entry next to two lists. */
  widenEntry(outer: Pane, list: Pane, entry: Pane) {
    this.layout = widenEntry(this.layout, outer, list, entry);
  }

  resize(path: string, ratio: number) {
    this.layout = resize(this.layout, path, ratio);
  }

  /** What the tab shows now, even if it is frozen. */
  get shown(): SavedViews {
    // Panes that show nothing yet are not restored, so they do not count.
    const kept = this.panes.filter((p) => p.navigation.current);
    const links = kept.flatMap((p, i): [number, number][] => (p.follower ? [[i, kept.indexOf(p.follower)]] : []));
    return {
      layout: convert(this.layout, (p) => p.navigation.current),
      active: Math.max(0, kept.indexOf(this.pane)),
      ...(links.length && { links }),
    };
  }

  get saved(): SavedTab {
    return { ...(this.name && { name: this.name }), ...(this.#frozen ?? this.shown), ...(this.frozen && { frozen: true }) };
  }
}

/** The tabs of a window. */
export class Workspace {
  id = "";
  tabs = $state.raw<Tab[]>([]);
  sidebar = $state(true);
  /**
   * The lists in the sidebar that the user has closed. Those that begin closed
   * are here once the user has opened them.
   */
  folded = $state.raw<string[]>([]);
  searching = $state(false);
  /** Whether the list of all tabs is open. */
  overview = $state(false);
  /** The tab whose name the user is changing. */
  renaming = $state.raw<Tab>();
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
    return { tabs: this.tabs.map((t) => t.saved), current: this.tabs.indexOf(this.tab), sidebar: this.sidebar, folded: this.folded };
  }

  restore(text: string) {
    const { tabs, current, sidebar, folded = [] } = readWindow(text);
    this.tabs = tabs.map((tab) => new Tab(this, tab));
    this.sidebar = sidebar;
    this.folded = folded;
    this.select(this.tabs[current]);
  }

  select(tab: Tab) {
    if (tab !== this.#current) this.#current?.leave();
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

  /** Opens a tab for whatever the user turns to next. Until then, it shows the overview of the current stage. */
  #openUnused() {
    const stageId = this.tab.pane.navigation.current?.stageId;
    this.open([stageId ? { stageId, view: "stage" } : undefined]);
    this.tab.start = this.tab.pane.navigation.current;
  }

  /**
   * Shows an entry of the sidebar: where the user has not chosen anything yet, or else in the
   * tab that has only this entry, or else in a new one.
   */
  openEntry(route: Route) {
    if (asksForTab(window.event)) return this.open([route]);
    if (this.tab.unused) return this.tab.pane.navigation.go(route);
    // If several tabs show it, the user stays in the current one.
    const existing = [this.tab, ...this.tabs].find((tab) => !tab.split && tab.pane.navigation.current && sameEntry(tab.pane.navigation.current, route));
    if (existing) this.select(existing);
    else this.open([route]);
  }

  #add(tab: Tab, after: Tab) {
    this.tabs = this.tabs.toSpliced(this.tabs.indexOf(after) + 1, 0, tab);
    this.select(tab);
  }

  /** Lets the user change the name of a split tab. Other tabs are called like their view. */
  startRenaming(tab: Tab) {
    if (tab.split) this.renaming = tab;
  }

  /** Gives the tab a name. Without one, it gets back its usual title. */
  finishRenaming(name: string) {
    if (this.renaming) this.renaming.name = name.trim();
    this.renaming = undefined;
  }

  /** Moves a tab to a gap between the others. The first one is before all tabs. */
  moveTab(tab: Tab, gap: number) {
    const index = this.tabs.indexOf(tab);
    if (index < 0) return; // closed in the meantime
    this.tabs = this.tabs.toSpliced(index, 1).toSpliced(gap > index ? gap - 1 : gap, 0, tab);
  }

  /** Closes a tab, unless it is frozen. */
  close(tab: Tab) {
    if (!tab.frozen) this.#remove(tab);
  }

  #remove(tab: Tab) {
    // Go remembers the last window with its tabs.
    if (this.tabs.length === 1) return void Window.Close();
    const index = this.tabs.indexOf(tab);
    this.tabs = this.tabs.filter((other) => other !== tab);
    if (tab === this.tab) this.select(this.tabs[Math.min(index, this.tabs.length - 1)]);
  }

  /**
   * Puts views next to a pane. Only a split tab changes, unless it is frozen. Any
   * other one stays as it is, and a new tab shows its views together with the others. Returns the
   * pane they are next to now, if there was room.
   */
  arrange(views: Layout<Route | undefined>, side: Side, beside: Pane): Pane | undefined {
    const { tab } = beside;
    if (!tab.takes(viewsOf(views).length)) return undefined;
    if (!tab.frozen && (tab.split || beside.asking)) {
      tab.insert(views, side, beside);
      return beside;
    }
    const split = new Tab(this, tab.shown, tab);
    const pane = split.panes[tab.panes.indexOf(beside)];
    split.insert(views, side, pane);
    this.#add(split, tab);
    return pane;
  }

  /** Shows an entry of a list next to it. From then on, that pane shows what the user selects in the list. */
  openFollower(route: Route, list: Pane) {
    const leader = this.arrange({ view: route }, "right", list);
    if (!leader) return;
    const { tab } = leader;
    leader.follower = tab.pane;
    const outer = tab.panes.find((p) => p.follower === leader);
    if (outer) tab.widenEntry(outer, leader, tab.pane);
  }

  /** Shows the entry of a list that the user has clicked on: next to the list, or in its place if there is no room. */
  showBeside(route: Route, list: Pane) {
    if (asksForTab(window.event)) this.open([route]);
    else if (list.follower) this.#replaceEntry(list.follower, route);
    else if (list.tab.full) list.navigation.go(route);
    else this.openFollower(route, list);
  }

  /** Shows another entry. If the old one was a list itself, what stood next to it belonged to that and goes as well, unless the tab is frozen. */
  #replaceEntry(pane: Pane, route: Route) {
    const { follower } = pane;
    if (follower && !pane.tab.frozen && JSON.stringify(route) !== JSON.stringify(pane.navigation.current)) pane.tab.close(follower);
    pane.navigation.replace(route);
  }

  /** Closes a list in the sidebar, or opens it again. */
  toggleFolded(list: string) {
    this.folded = this.folded.includes(list) ? this.folded.filter((l) => l !== list) : [...this.folded, list];
  }

  /** Splits a pane and lets the user choose what to show there. */
  split(side: Side, pane = this.tab.pane) {
    this.arrange({ view: undefined }, side, pane);
  }

  /** Closes one of several views. A tab that shows the same as its source again is no longer needed. */
  closePane(pane: Pane) {
    const { tab } = pane;
    if (!tab.split || tab.frozen) return;
    tab.close(pane);
    if (!tab.split && this.renaming === tab) this.renaming = undefined;
    const { source } = tab;
    if (!source || !this.tabs.includes(source) || !showsSame(tab, source)) return;
    this.select(source);
    this.close(tab);
  }

  /** Moves a tab to a window of its own. */
  async detach(tab: Tab) {
    if (this.tabs.length === 1) return;
    await openTabs([tab.saved]);
    this.#remove(tab);
  }

  #toggleFrozen(tab: Tab) {
    if (tab.frozen) tab.unfreeze();
    else tab.freeze();
    if (!tab.split && this.renaming === tab) this.renaming = undefined;
  }

  /** Carries out a command of a menu, as Go names it. */
  run(command: string) {
    const { tab, menuTab = tab, menuRoute } = this;
    const turn = (by: number) => this.select(this.tabs.at((this.tabs.indexOf(tab) + by) % this.tabs.length)!);
    const { navigation } = tab.pane;
    const commands: Record<string, () => void> = {
      newTab: () => this.#openUnused(),
      closeTab: () => this.close(tab),
      nextTab: () => turn(1),
      previousTab: () => turn(-1),
      showTabs: () => (this.overview = this.tabs.length > 1),
      renameTab: () => this.startRenaming(tab),
      detachTab: () => this.detach(tab),
      freezeTab: () => this.#toggleFrozen(tab),
      closeThisTab: () => this.close(menuTab),
      renameThisTab: () => this.startRenaming(menuTab),
      detachThisTab: () => this.detach(menuTab),
      freezeThisTab: () => this.#toggleFrozen(menuTab),
      closeOtherTabs: () => {
        this.tabs = this.tabs.filter((other) => other === menuTab || other.frozen);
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
    const frozen = tab?.frozen === true;
    // A frozen tab must not get lost, even if it has only the overview, which has no route.
    const layout: Layout<Route | undefined> | undefined = readLayout(tab?.layout ?? tab, isRoute) ?? (frozen ? { view: undefined } : undefined);
    if (!layout) return [];
    const last = viewsOf(layout).length - 1;
    const name = last > 0 && typeof tab.name === "string" ? tab.name : "";
    return [{ name, layout, active: numberUpTo(last, tab.active), links: readLinks(tab.links, last), frozen }];
  });
  const sidebar = saved?.sidebar !== false;
  const folded = (Array.isArray(saved?.folded) ? saved.folded : []).filter((list) => typeof list === "string");
  if (!tabs.length) return { tabs: [{ layout: { view: undefined }, active: 0 }], current: 0, sidebar, folded };
  return { tabs, current: numberUpTo(tabs.length - 1, saved?.current), sidebar, folded };
}

function readLinks(saved: unknown, last: number): [number, number][] {
  const isNumber = (value: unknown) => Number.isInteger(value) && Number(value) >= 0 && Number(value) <= last;
  return (Array.isArray(saved) ? saved : []).filter((link) => Array.isArray(link) && link.length === 2 && link.every(isNumber) && link[0] !== link[1]);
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
