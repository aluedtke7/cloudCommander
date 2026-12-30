import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import type { IconName } from "./Icon.svelte";
import { kindOf } from "./kinds";
import type { Route } from "./navigation.svelte";
import { ownNames } from "./ownNames.svelte";
import { t } from "./preferences.svelte";
import { iconOf, titleOf } from "./routes";
import { shownRoute, stages } from "./stages.svelte";
import type { TabEntry } from "./tabList";
import type { Pane, Tab } from "./workspace.svelte";

/** How a tab, or something that leads to a view, presents itself. */
export type Description = { title: string; icon: IconName; stages: Stage[]; details: string };

export function describeRoute(route: Route | undefined): Description {
  const title = (route && titleOf(route)) || t("shell.overview");
  return { title, icon: route ? iconOf(route) : "key", stages: stagesOf([route]), details: title };
}

export function describeTab(tab: Tab): Description {
  if (!tab.split) return describePane(tab.pane);
  return {
    title: tab.name || splitTitle(tab),
    icon: "split",
    stages: stagesOf(tab.panes.map(routeOf)),
    details: tab.panes.map((pane) => describePane(pane).title).join("\n"),
  };
}

/** Describes a tab for a list of all. A split one is about the titles of its views. */
export function entryOf(tab: Tab): TabEntry {
  const { title, icon, stages } = describeTab(tab);
  const route = routeOf(tab.pane);
  const note = tab.split ? tab.panes.map((pane) => describePane(pane).title).join(", ") : route ? kindOf(route) : "";
  return { tab, title, icon, stages, note };
}

/** What a split tab is called until the user names it. */
export const splitTitle = (tab: Tab): string => t("shell.splitView", { count: String(tab.panes.length) });

export function describePane(pane: Pane): Description {
  if (!pane.asking) return describeRoute(routeOf(pane));
  return { title: t("chooser.view"), icon: "plus", stages: [], details: t("chooser.view") };
}

/** What a pane really shows. Without a route of its own, that is the first stage. */
export function routeOf(pane: Pane): Route | undefined {
  return pane.asking ? undefined : shownRoute(pane.navigation.current);
}

function stagesOf(routes: (Route | undefined)[]): Stage[] {
  const ids = new Set(routes.flatMap(stageIdsOf));
  return stages.views.map((v) => v.stage).filter((stage) => ids.has(stage.id));
}

function stageIdsOf(route: Route | undefined): (string | undefined)[] {
  if (route?.view === "ownDashboard") return ownNames.all[route.dashboard]?.stages ?? [];
  if (route?.view === "parameterComparison") return [route.stageId, route.other];
  return [route?.stageId];
}
