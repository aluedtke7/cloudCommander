import { parameterContent } from "../parameters/content";
import { secretContent } from "../secrets/content";
import { contentMenu, type Content } from "./contentMenu.svelte";
import { favourites } from "./favourites.svelte";
import type { Route } from "./navigation.svelte";
import { resourceOf } from "./routes";
import { workspace } from "./workspace.svelte";

/**
 * Lets the context menu of an element open its route elsewhere, and show the content of a parameter or
 * a secret if it can be read. Go has registered the menus by these names.
 */
export function offerPlaces(e: MouseEvent & { currentTarget: HTMLElement }, route: Route, readable = true) {
  workspace.menuRoute = route;
  const resource = resourceOf(route);
  const parts = ["place"];
  if (workspace.tab.full) parts.push("full");
  if (resource) parts.push(favourites.has(route.stageId, resource) ? "favourite" : "resource");
  const content = readable ? contentAt(route) : undefined;
  if (content) {
    contentMenu.target = content;
    parts.push("content");
  }
  e.currentTarget.style.setProperty("--custom-contextmenu", parts.join("-"));
}

function contentAt(route: Route): Content | undefined {
  if (route.view === "secret") return secretContent(route.stageId, route.secret);
  if (route.view === "parameter") return parameterContent(route.stageId, route.parameter);
  return undefined;
}

const commands = ["openRight", "openBelow", "openInTab", "openInWindow", "toggleFavourite"];

/** Whether a command is about the entry whose context menu is open. */
export function isPlaceCommand(command: string): boolean {
  return commands.includes(command);
}
