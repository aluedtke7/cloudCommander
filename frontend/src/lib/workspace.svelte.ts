import { Window } from "@wailsio/runtime";
import { getContext, setContext } from "svelte";
import { Windows } from "../../bindings/github.com/aluedtke7/cloudCommander";
import { Navigation, type Route } from "./navigation.svelte";
import { isRoute } from "./routes";

/** What is saved of a tab: one route, or two if it is split. */
type SavedTab = { routes: (Route | undefined)[]; active: number; ratio: number };
type SavedWindow = { tabs: SavedTab[]; current: number; sidebar: boolean };

let lastId = 0;

/** A place that shows a view: a whole tab, or half of it. */
export class Pane {
  readonly id = ++lastId;
  readonly navigation: Navigation;
  #waiting = new Set<() => void>();

  constructor(
    readonly tab: Tab,
    route: Route | undefined,
  ) {
    this.navigation = new Navigation(route, (route) => tab.owner.open([route]));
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
  panes = $state.raw<Pane[]>([]);
  /** The width of the left half, as a part of the whole. */
  ratio = $state(0.5);
  /** A restored tab loads nothing until the user turns to it. */
  opened = $state(false);
  #active = $state(0);

  constructor(
    readonly owner: Workspace,
    { routes, active, ratio }: SavedTab,
  ) {
    this.panes = routes.map((route) => new Pane(this, route));
    this.#active = active;
    this.ratio = ratio;
  }

  /** The half the user works in. */
  get pane(): Pane {
    return this.panes[this.#active];
  }

  get split(): boolean {
    return this.panes.length > 1;
  }

  activate(pane: Pane) {
    this.#active = this.panes.indexOf(pane);
  }

  /** Shows a route in the right half. */
  openBeside(route: Route | undefined) {
    this.panes = [this.panes[0], new Pane(this, route)];
    this.#active = 1;
  }

  closePane(pane: Pane) {
    if (!this.split) return;
    this.panes = this.panes.filter((p) => p !== pane);
    this.#active = 0;
  }

  toggleSplit() {
    if (this.split) this.closePane(this.panes.find((p) => p !== this.pane)!);
    else this.openBeside(this.pane.navigation.current);
  }

  get saved(): SavedTab {
    return { routes: this.panes.map((p) => p.navigation.current), active: this.#active, ratio: this.ratio };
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

  /** Opens a tab next to the current one. Two routes stand side by side. */
  open(routes: (Route | undefined)[]) {
    const tab = new Tab(this, { routes, active: 0, ratio: 0.5 });
    this.tabs = this.tabs.toSpliced(this.tabs.indexOf(this.tab) + 1, 0, tab);
    this.select(tab);
  }

  close(tab: Tab) {
    // Go remembers the last window with its tabs.
    if (this.tabs.length === 1) return void Window.Close();
    const index = this.tabs.indexOf(tab);
    this.tabs = this.tabs.filter((other) => other !== tab);
    if (tab === this.tab) this.select(this.tabs[Math.min(index, this.tabs.length - 1)]);
  }

  /** Moves a tab to a window of its own. */
  async detach(tab: Tab) {
    if (this.tabs.length === 1) return;
    await openWindow([tab.saved]);
    this.close(tab);
  }

  /** Carries out a command of a menu, as Go names it. */
  run(command: string) {
    const { tab, menuTab = tab } = this;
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
      split: () => tab.toggleSplit(),
      sidebar: () => (this.sidebar = !this.sidebar),
      search: () => (this.searching = true),
      back: () => navigation.back(),
      forward: () => navigation.forward(),
    };
    commands[command]?.();
  }
}

/** Opens a window with the given tabs. */
export function openWindow(tabs: SavedTab[]): Promise<void> {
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
    const routes = (Array.isArray(tab?.routes) ? tab.routes : []).filter(isRoute).slice(0, 2);
    if (!routes.length) return [];
    const ratio = Number(tab.ratio) > 0 && Number(tab.ratio) < 1 ? Number(tab.ratio) : 0.5;
    return [{ routes, active: tab.active === 1 && routes.length > 1 ? 1 : 0, ratio }];
  });
  if (!tabs.length) return { tabs: [{ routes: [undefined], active: 0, ratio: 0.5 }], current: 0, sidebar: saved?.sidebar !== false };
  const current = Math.min(Math.max(0, Math.trunc(Number(saved?.current)) || 0), tabs.length - 1);
  return { tabs, current, sidebar: saved?.sidebar !== false };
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
