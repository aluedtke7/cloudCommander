import { Graph, layout as dagre } from "@dagrejs/dagre";
import type { Flow, State, Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";

/** Something to draw: a step, several quiet steps in one, or a step with steps inside. */
export type Box = {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
  states: State[];
  inner: { x: number; y: number; layout: Layout }[];
};
export type Point = { x: number; y: number };
/** A transition. It was taken if the execution went this way. */
export type Line = { from: string; to: string; caught: boolean; taken: boolean; points: Point[] };
export type Layout = { width: number; height: number; boxes: Box[]; lines: Line[] };

export type Options = {
  steps: Map<string, Step>;
  /** IDs of groups the user has opened. */
  open: Set<string>;
  /** False shows every step on its own. */
  group: boolean;
  selected: string;
};

const box = { width: 236, height: 50 };
const padding = 14;
const header = 50;
/** Room for the width of lines. */
const margin = 4;

/** Arranges a flow from top to bottom. */
export function layout(flow: Flow, options: Options): Layout {
  const states = visibleStates(flow, options.steps);
  const groups = options.group ? grouped(states, options) : states.map((s) => [s]);
  const graph = new Graph().setGraph({ rankdir: "TB", nodesep: 26, ranksep: 44 });
  graph.setDefaultEdgeLabel(() => ({}));
  const boxes = new Map<string, Box>();
  const owner = new Map<string, string>();
  for (const members of groups) {
    const id = members[0].name;
    const b: Box = { id, x: 0, y: 0, ...box, states: members, inner: [] };
    let x = padding;
    for (const inner of members[0].flows ?? []) {
      const l = layout(inner, options);
      if (!l.boxes.length) continue;
      b.inner.push({ x, y: header, layout: l });
      x += l.width + padding;
      b.height = Math.max(b.height, header + l.height + padding);
    }
    if (b.inner.length) b.width = Math.max(b.width, x);
    // A narrow inside belongs in the middle.
    const spare = (b.width - x) / 2;
    if (b.inner.length && spare > 0) for (const i of b.inner) i.x += spare;
    boxes.set(id, b);
    graph.setNode(id, { width: b.width, height: b.height });
    for (const s of members) owner.set(s.name, id);
  }
  const caught = new Map<string, boolean>();
  const taken = new Set<string>();
  for (const s of states) {
    for (const next of s.next ?? []) {
      const [from, to] = [owner.get(s.name)!, owner.get(next.to)];
      if (!to || from === to || !drawn(next.kind, options.steps.get(s.name))) continue;
      const id = JSON.stringify([from, to]);
      caught.set(id, (caught.get(id) ?? true) && next.kind === "catch");
      if (options.steps.get(s.name)?.next?.includes(next.to)) taken.add(id);
      graph.setEdge(from, to);
    }
  }
  dagre(graph);
  for (const [id, b] of boxes) {
    const node = graph.node(id);
    b.x = node.x - b.width / 2;
    b.y = node.y - b.height / 2;
  }
  const lines = graph.edges().map(({ v, w }) => {
    const id = JSON.stringify([v, w]);
    return { from: v, to: w, caught: caught.get(id)!, taken: taken.has(id), points: graph.edge(v, w).points };
  });
  // Taken ones are drawn last, on top of the others.
  lines.sort((a, b) => Number(a.taken) - Number(b.taken));
  return cropped([...boxes.values()], lines);
}

/** Measures boxes and lines. The size of dagre leaves out lines that pass by. */
function cropped(boxes: Box[], lines: Line[]): Layout {
  if (!boxes.length) return { width: 0, height: 0, boxes, lines };
  const points = lines.flatMap((l) => l.points);
  const xs = [...boxes.flatMap((b) => [b.x, b.x + b.width]), ...points.map((p) => p.x)];
  const ys = [...boxes.flatMap((b) => [b.y, b.y + b.height]), ...points.map((p) => p.y)];
  const [left, top] = [Math.min(...xs) - margin, Math.min(...ys) - margin];
  return {
    width: Math.max(...xs) + margin - left,
    height: Math.max(...ys) + margin - top,
    boxes: boxes.map((b) => ({ ...b, x: b.x - left, y: b.y - top })),
    lines: lines.map((l) => ({ ...l, points: l.points.map((p) => ({ x: p.x - left, y: p.y - top })) })),
  };
}

/**
 * Draws a smooth line from the first point to the last, as an SVG path (cubic
 * B-spline). The points between only attract it, so it has no corners and stays
 * within the area of the points.
 */
export function curve(points: Point[]): string {
  const [first, last] = [points[0], points.at(-1)!];
  // Three equal points hold the line at its ends.
  const anchors = [first, first, ...points, last, last];
  let path = `M${first.x} ${first.y}`;
  for (let i = 1; i < anchors.length - 2; i++) {
    const [from, to, after] = [anchors[i], anchors[i + 1], anchors[i + 2]];
    const parts = [blend(from, to, 1 / 3), blend(from, to, 2 / 3), blend(blend(from, to, 2 / 3), blend(to, after, 1 / 3), 1 / 2)];
    path += "C" + parts.map((p) => `${p.x} ${p.y}`).join(" ");
  }
  return path;
}

/** The point between a and b, at 0 it is a. */
function blend(a: Point, b: Point, share: number): Point {
  return { x: a.x + (b.x - a.x) * share, y: a.y + (b.y - a.y) * share };
}

/** The way into an error handler is only drawn if it was taken. */
function drawn(kind: string, step?: Step): boolean {
  return kind !== "catch" || !!step?.caught;
}

/** Leaves out error handlers that were not needed. */
function visibleStates(flow: Flow, steps: Map<string, Step>): State[] {
  const all = new Map((flow.states ?? []).map((s) => [s.name, s]));
  const reached = new Set<string>();
  const visit = (name: string) => {
    const state = all.get(name);
    if (!state || reached.has(name)) return;
    reached.add(name);
    for (const next of state.next ?? []) if (drawn(next.kind, steps.get(name))) visit(next.to);
  };
  visit(flow.startAt);
  return [...all.values()].filter((s) => reached.has(s.name) || (steps.get(s.name)?.status ?? "waiting") !== "waiting");
}

/** Joins chains of steps that have the same unremarkable result. */
function grouped(states: State[], { steps, open, selected }: Options): State[][] {
  const follows = (s: State) => (s.next ?? []).filter((n) => n.kind !== "catch");
  const incoming = new Map<string, number>();
  for (const s of states) for (const n of follows(s)) incoming.set(n.to, (incoming.get(n.to) ?? 0) + 1);
  const quiet = (s: State) => {
    const step = steps.get(s.name);
    return (
      s.name !== selected &&
      !s.flows?.length &&
      follows(s).length <= 1 &&
      (step?.status === "succeeded" || step?.status === "waiting" || !step)
    );
  };
  const byName = new Map(states.map((s) => [s.name, s]));
  const done = new Set<string>();
  const result: State[][] = [];
  for (const s of states) {
    if (done.has(s.name)) continue;
    const chain = [s];
    done.add(s.name);
    while (quiet(chain[0])) {
      const next = byName.get(follows(chain.at(-1)!)[0]?.to);
      if (!next || done.has(next.name) || incoming.get(next.name) !== 1 || !quiet(next)) break;
      if (steps.get(next.name)?.status !== steps.get(s.name)?.status) break;
      chain.push(next);
      done.add(next.name);
    }
    if (chain.length < 3 || open.has(s.name)) result.push(...chain.map((c) => [c]));
    else result.push(chain);
  }
  return result;
}

/** Counts all steps, including the ones inside of others. */
export function countStates(flow: Flow): number {
  return (flow.states ?? []).reduce((n, s) => n + 1 + (s.flows ?? []).reduce((m, f) => m + countStates(f), 0), 0);
}

/** Lists all steps in the order they usually run, with the depth of nesting. */
export function allStates(flow: Flow, depth = 0): { state: State; depth: number }[] {
  return (flow.states ?? []).flatMap((state) => [
    { state, depth },
    ...(state.flows ?? []).flatMap((f) => allStates(f, depth + 1)),
  ]);
}
