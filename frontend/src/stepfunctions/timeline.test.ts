import { expect, test } from "vitest";
import type { State, Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { foldShort, longest, span, ticks } from "./timeline";

const start = new Date("2026-12-24T02:00:00Z").getTime();
const none = { succeeded: 0, failed: 0, aborted: 0, running: 0, started: 0 };
const at = (seconds: number) => new Date(start + seconds * 1000).toISOString();
const step = (name: string, from?: number, to?: number, change: object = {}): Step =>
  ({
    name,
    status: from === undefined ? "waiting" : "succeeded",
    started: from === undefined ? null : at(from),
    stopped: to === undefined ? null : at(to),
    counts: none,
    executionCounts: none,
    ...change,
  }) as unknown as Step;
const listed = (name: string, depth = 0, flows: object[] = []) => ({ state: { name, flows } as unknown as State, depth });
const byName = (...steps: Step[]) => new Map(steps.map((s) => [s.name, s]));

test("marks the axis with round numbers", () => {
  const labels = (seconds: number) => ticks(seconds * 1000).map((t) => t.label);
  expect(labels(862)).toEqual(["0", "2 min", "4 min", "6 min", "8 min", "10 min", "12 min", "14 min"]);
  expect(labels(3)).toEqual(["0", "1 s", "2 s", "3 s"]);
  expect(labels(26 * 3600)).toEqual(["0", "6 h", "12 h", "18 h", "24 h"]);
  expect(labels(365 * 86400).length).toBeLessThanOrEqual(9);
  expect(labels(0)).toEqual(["0"]);
});

test("measures steps from the start of the execution", () => {
  expect(span(step("a", 1, 3), start, 0)).toEqual({ from: 1000, to: 3000 });
  expect(span(step("a", 1), start, start + 9000)).toEqual({ from: 1000, to: 9000 }); // still running
  expect(span(step("a", 2), start, start)).toEqual({ from: 2000, to: 2000 }); // the clocks differ
  expect(span(step("a"), start, 0)).toBeUndefined();
});

test("folds steps that are too short to see", () => {
  const steps = byName(step("a", 0, 1), step("b", 1, 2), step("c", 2, 3), step("long", 3, 900), step("x"), step("y"), step("z"));
  const states = ["a", "b", "c", "long", "x", "y", "z"].map((n) => listed(n));
  const rows = (change: object = {}) =>
    foldShort(states, { steps, length: 900_000, selected: "", open: new Set(), ...change }).map((r) => r.members.length);
  expect(rows()).toEqual([3, 1, 3]);
  expect(rows({ selected: "b" })).toEqual([1, 1, 1, 1, 3]);
  expect(rows({ open: new Set(["x"]) })).toEqual([3, 1, 1, 1, 1]);
});

test("never folds steps with tasks or across levels", () => {
  const steps = byName(step("a", 0, 1), step("ecs", 1, 2, { counts: { ...none, succeeded: 1 } }), step("c", 2, 3), step("d", 3, 4), step("e", 4, 5));
  const states = [listed("a"), listed("ecs"), listed("c"), listed("d", 1), listed("e", 1)];
  expect(foldShort(states, { steps, length: 900_000, selected: "", open: new Set() })).toHaveLength(5);
});

test("names the longest step on the outermost level", () => {
  const steps = byName(step("map", 0, 90), step("inner", 0, 95), step("b", 90, 100));
  expect(longest([listed("map"), listed("inner", 1), listed("b")], steps, start, 0)).toEqual({ name: "map", time: 90_000 });
  expect(longest([listed("w")], byName(step("w")), start, 0)).toBeUndefined();
});
