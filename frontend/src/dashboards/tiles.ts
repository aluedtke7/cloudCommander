import { Kind, type Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
import { TileKind, TileView, type Tile } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
import type { IconName } from "../lib/Icon.svelte";

/** What each kind of tile can show. The first of each is the default, as in Go. */
export const kinds: Record<string, { icon: IconName; resource?: Kind; metrics: string[]; views: TileView[] }> = {
  [TileKind.TileQueue]: { icon: "queue", resource: Kind.Queue, metrics: ["ready", "age", "sent"], views: [TileView.ViewNumber, TileView.ViewChart] },
  [TileKind.TileFunction]: { icon: "lambda", resource: Kind.Function, metrics: ["errors", "calls", "throttles", "p95"], views: [TileView.ViewNumber, TileView.ViewChart] },
  [TileKind.TileService]: { icon: "box", resource: Kind.ECSService, metrics: ["tasks", "cpu", "memory"], views: [TileView.ViewNumber, TileView.ViewChart] },
  [TileKind.TileAlarms]: { icon: "warning", metrics: [], views: [TileView.ViewList] },
  [TileKind.TileExecutions]: { icon: "flow", resource: Kind.StateMachine, metrics: [], views: [TileView.ViewList] },
  [TileKind.TileLogs]: { icon: "lines", resource: Kind.LogGroup, metrics: [], views: [TileView.ViewList] },
};

/** The kinds the user can choose. A widget comes from a dashboard of CloudWatch. */
export const chosenKinds = [TileKind.TileQueue, TileKind.TileFunction, TileKind.TileService, TileKind.TileAlarms, TileKind.TileExecutions, TileKind.TileLogs] as const;

export const iconOf = ({ kind }: Pick<Tile, "kind">): IconName => kinds[kind]?.icon ?? "dashboard";

/** The views of a tile. ECS only knows how many tasks run now, so there is no chart of that. */
export function viewsOf({ kind, metric }: Pick<Tile, "kind" | "metric">): TileView[] {
  return metric === "tasks" ? [TileView.ViewNumber] : (kinds[kind]?.views ?? []);
}

/** Whether a tile can be shown, or still lacks something. */
export function isComplete({ kind, stages, resource }: Tile): boolean {
  return !!stages?.length && (!kinds[kind]?.resource || !!resource);
}

/** Turns a tile into one of another kind. What does not fit begins with the default. */
export function withKind(tile: Tile, kind: TileKind): Tile {
  const { metrics, views } = kinds[kind];
  return { ...tile, kind, resource: null, metric: metrics[0] ?? "", view: views[0], width: views[0] === TileView.ViewList ? 2 : 1 };
}

export function withMetric(tile: Tile, metric: string): Tile {
  const views = viewsOf({ kind: tile.kind, metric });
  return { ...tile, metric, view: views.includes(tile.view) ? tile.view : views[0] };
}

/** Moves a tile to the place of another one. */
export function moveTile(tiles: Tile[], id: string, to: number): Tile[] {
  const from = tiles.findIndex((t) => t.id === id);
  if (from < 0 || to < 0 || to >= tiles.length || from === to) return tiles;
  const rest = tiles.toSpliced(from, 1);
  return rest.toSpliced(to, 0, tiles[from]);
}

/** Returns the tiles of a draft, with those that were added elsewhere since the user began to work on it. */
export function withAdded(draft: Tile[], saved: Tile[], known: string[]): Tile[] {
  return [...draft, ...saved.filter((tile) => !known.includes(tile.id) && !draft.some((d) => d.id === tile.id))];
}

/** The name of a cluster belongs to that of its service, as it may exist in several. */
export function nameOfResource({ kind, name, parent }: Resource): string {
  return kind === Kind.ECSService ? `${name} (${parent.slice(parent.lastIndexOf("/") + 1)})` : name;
}

/** The resources of several stages, each name only once. */
export function distinct(resources: Resource[]): Resource[] {
  const found = new Map<string, Resource>();
  for (const r of resources) if (!found.has(r.name)) found.set(r.name, r);
  return [...found.values()].sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()));
}

/** Whether a number is a reason to look closer. */
export const isBad = ({ kind, metric }: Pick<Tile, "kind" | "metric">, value: number): boolean => kind === TileKind.TileFunction && (metric === "errors" || metric === "throttles") && value > 0;
