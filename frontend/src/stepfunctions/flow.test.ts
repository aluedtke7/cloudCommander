import { expect, test } from "vitest";
import type { Flow, State, Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { allStates, curve, countStates, layout, type Options } from "./flow";

const state = (name: string, next: string[] = [], change: object = {}): State =>
  ({ name, type: "Task", next: next.map((to) => ({ to, kind: "next" })), flows: [], ...change }) as unknown as State;
const flow = (...states: State[]): Flow => ({ startAt: states[0].name, states });
const options = (steps: Record<string, string>, change: Partial<Options> = {}): Options => ({
  steps: new Map(Object.entries(steps).map(([name, status]) => [name, { name, status, caught: false } as unknown as Step])),
  open: new Set(),
  group: true,
  selected: "",
  ...change,
});
const names = (f: Flow, o: Options) => layout(f, o).boxes.map((b) => b.states.map((s) => s.name).join(""));

const chain = flow(state("a", ["b"]), state("b", ["c"]), state("c", ["d"]), state("d", ["e"]), state("e", ["f"]), state("f"));

test("joins quiet steps with the same result", () => {
  const steps = { a: "succeeded", b: "succeeded", c: "succeeded", d: "failed", e: "waiting", f: "waiting" };
  expect(names(chain, options(steps))).toEqual(["abc", "d", "e", "f"]);
  expect(names(chain, options(steps, { group: false }))).toHaveLength(6);
  expect(names(chain, options(steps, { open: new Set(["a"]) }))).toHaveLength(6);
  expect(names(chain, options(steps, { selected: "b" }))).toHaveLength(6);
});

test("draws from top to bottom", () => {
  const { boxes, lines } = layout(chain, options({}, { group: false }));
  expect(boxes.map((b) => b.y)).toEqual(boxes.map((b) => b.y).sort((a, b) => a - b));
  expect(lines).toHaveLength(5);
});

test("keeps branches apart", () => {
  const f = flow(state("a", ["b", "c"], { type: "Choice" }), state("b", ["d"]), state("c", ["d"]), state("d"));
  const [, b, c] = layout(f, options({})).boxes;
  expect(b.y).toBe(c.y);
  expect(b.x + b.width <= c.x || c.x + c.width <= b.x).toBe(true);
});

test("puts the inside of a step into its box", () => {
  const inner = flow(state("x"));
  const map = state("map", [], { type: "Map", flows: [inner, flow(state("y"))] });
  const [box] = layout(flow(map), options({})).boxes;
  expect(box.inner).toHaveLength(2);
  for (const i of box.inner) {
    expect(i.x + i.layout.width).toBeLessThanOrEqual(box.width);
    expect(i.y + i.layout.height).toBeLessThanOrEqual(box.height);
  }
  expect(countStates(flow(map))).toBe(3);
  expect(allStates(flow(map)).map((s) => s.depth)).toEqual([0, 1, 1]);
});

test("shows an error handler only if it ran", () => {
  const f = flow(state("a", [], { next: [{ to: "b", kind: "next" }, { to: "oops", kind: "catch" }] }), state("b"), state("oops"));
  expect(names(f, options({ a: "succeeded", b: "succeeded", oops: "waiting" }))).toEqual(["a", "b"]);
  const failed = options({ a: "failed", b: "waiting", oops: "succeeded" });
  failed.steps.get("a")!.caught = true;
  const l = layout(f, failed);
  expect(l.boxes).toHaveLength(3);
  expect(l.lines.find((line) => line.to === "oops")?.caught).toBe(true);
});

test("survives loops", () => {
  const f = flow(state("wait", ["check"]), state("check", ["wait", "done"], { type: "Choice" }), state("done"));
  expect(layout(f, options({})).boxes).toHaveLength(3);
});

test("has room for lines that pass by the boxes", () => {
  const map = (name: string, next: string[]) => state(name, next, { type: "Map", flows: [flow(state(name + "-inner"))] });
  const f = flow(
    state("fetch", ["check"]),
    state("check", ["update", "fail", "rollback", "success"], { type: "Choice" }),
    state("fail"),
    map("rollback", ["update"]),
    map("update", ["success"]),
    state("success"),
  );
  const { width, height, lines, boxes } = layout(f, options({}));
  const points = lines.flatMap((l) => l.points);
  expect(Math.max(...points.map((p) => p.x))).toBeGreaterThan(Math.max(...boxes.map((b) => b.x + b.width)));
  expect(Math.min(...points.map((p) => p.x))).toBeLessThan(Math.min(...boxes.map((b) => b.x)));
  for (const p of points) {
    expect(p.x).toBeGreaterThanOrEqual(0);
    expect(p.x).toBeLessThanOrEqual(width);
    expect(p.y).toBeGreaterThanOrEqual(0);
    expect(p.y).toBeLessThanOrEqual(height);
  }
});

test("marks the way the execution went", () => {
  const f = flow(state("check", ["work", "done"], { type: "Choice" }), state("work", ["done"]), state("done"));
  const o = options({ check: "succeeded", work: "succeeded", done: "succeeded" }, { group: false });
  o.steps.get("check")!.next = ["work"];
  o.steps.get("work")!.next = ["done"];
  const taken = layout(f, o).lines.filter((l) => l.taken);
  expect(taken.map((l) => `${l.from}-${l.to}`).sort()).toEqual(["check-work", "work-done"]);
});

test("draws lines without corners", () => {
  const points = [{ x: 900, y: 0 }, { x: 500, y: 30 }, { x: 500, y: 80 }, { x: 600, y: 100 }];
  const numbers = curve(points).match(/-?[\d.]+(e-?\d+)?/g)!.map(Number);
  const drawn = Array.from({ length: numbers.length / 2 }, (_, i) => ({ x: numbers[2 * i], y: numbers[2 * i + 1] }));
  expect(drawn[0]).toEqual(points[0]);
  expect(drawn.at(-1)!.x).toBeCloseTo(600);
  expect(drawn.at(-1)!.y).toBeCloseTo(100);
  // Every third point is on the line. It arrives there and goes on in the same direction.
  for (let i = 3; i < drawn.length - 1; i += 3) {
    const [into, at, out] = [drawn[i - 1], drawn[i], drawn[i + 1]];
    expect(out.x - at.x).toBeCloseTo(at.x - into.x);
    expect(out.y - at.y).toBeCloseTo(at.y - into.y);
  }
  for (const p of drawn) {
    expect(p.x).toBeGreaterThan(499.99);
    expect(p.x).toBeLessThan(900.01);
  }
});
