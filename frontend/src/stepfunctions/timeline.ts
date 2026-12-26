import type { Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { total, type Listed } from "./tasks";

const [second, minute, hour, day] = [1000, 60_000, 3_600_000, 86_400_000];
const distances = [
  ...[1, 2, 5, 10, 15, 30].map((n) => n * second),
  ...[1, 2, 5, 10, 15, 30].map((n) => n * minute),
  ...[1, 2, 3, 6, 12].map((n) => n * hour),
];
const maxTicks = 8;

/** The marks of an axis from 0 to length, in milliseconds. */
export function ticks(length: number): { at: number; label: string }[] {
  const distance = distances.find((d) => length / d <= maxTicks) ?? Math.ceil(length / maxTicks / day) * day;
  const [unit, name] = distance < minute ? [second, "s"] : distance < hour ? [minute, "min"] : distance < day ? [hour, "h"] : [day, "d"];
  return Array.from({ length: Math.floor(length / distance) + 1 }, (_, i) => ({
    at: i * distance,
    label: i ? `${(i * distance) / unit} ${name}` : "0",
  }));
}

/** When a step ran, in milliseconds since the start of the execution. */
export type Span = { from: number; to: number };

/** Returns nothing for a step that has not started, or whose runs are unknown. */
export function span(step: Step, start: number, now: number): Span | undefined {
  if (!step.started) return undefined;
  const from = new Date(step.started).getTime() - start;
  const to = (step.stopped ? new Date(step.stopped).getTime() : now) - start;
  return { from: Math.max(0, from), to: Math.max(from, to, 0) };
}

/** A step, or several unremarkable ones in a row. */
export type TimelineRow = { id: string; members: Listed[] };

export type FoldOptions = {
  steps: Map<string, Step>;
  /** The length of the whole execution. */
  length: number;
  selected: string;
  /** IDs of rows the user has opened. */
  open: Set<string>;
};

/** Joins neighbours that were too short to see, or never ran. */
export function foldShort(states: Listed[], { steps, length, selected, open }: FoldOptions): TimelineRow[] {
  const kind = ({ state }: Listed): "short" | "waiting" | undefined => {
    const step = steps.get(state.name)!;
    if (state.name === selected || state.flows?.length || total(step.counts) + total(step.executionCounts)) return undefined;
    if (step.status === "waiting") return "waiting";
    const s = span(step, 0, 0);
    return step.status === "succeeded" && s && s.to - s.from < length / 100 ? "short" : undefined;
  };
  const rows: TimelineRow[] = [];
  for (let i = 0; i < states.length; ) {
    let end = i + 1;
    const first = kind(states[i]);
    while (first && end < states.length && kind(states[end]) === first && states[end].depth === states[i].depth) end++;
    const members = states.slice(i, end);
    const id = members[0].state.name;
    if (members.length < 3 || open.has(id)) rows.push(...members.map((m) => ({ id: m.state.name, members: [m] })));
    else rows.push({ id, members });
    i = end;
  }
  return rows;
}

/** The step on the outermost level that took longest. */
export function longest(states: Listed[], steps: Map<string, Step>, start: number, now: number): { name: string; time: number } | undefined {
  let found: { name: string; time: number } | undefined;
  for (const { state, depth } of states) {
    const s = depth === 0 && span(steps.get(state.name)!, start, now);
    if (s && s.to - s.from > (found?.time ?? 0)) found = { name: state.name, time: s.to - s.from };
  }
  return found;
}
