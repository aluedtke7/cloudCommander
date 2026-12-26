import { favourites } from "./favourites.svelte";
import type { Route } from "./navigation.svelte";
import { resourceOf } from "./routes";
import { workspace } from "./workspace.svelte";

/** Lets the context menu of an element open its route elsewhere. Go has registered the menus by these names. */
export function offerPlaces(e: MouseEvent & { currentTarget: HTMLElement }, route: Route) {
  workspace.menuRoute = route;
  const resource = resourceOf(route);
  const parts = ["place"];
  if (workspace.tab.full) parts.push("full");
  if (resource) parts.push(favourites.has(route.stageId, resource) ? "favourite" : "resource");
  e.currentTarget.style.setProperty("--custom-contextmenu", parts.join("-"));
}

const commands = ["openRight", "openBelow", "openInTab", "openInWindow", "toggleFavourite"];

/** Whether a command is about the entry whose context menu is open. */
export function isPlaceCommand(command: string): boolean {
  return commands.includes(command);
}
