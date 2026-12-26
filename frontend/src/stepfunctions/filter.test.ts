import { expect, test } from "vitest";
import type { Execution, Filter, StepTasks } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { important, matches, merge, needsInput, period, reloadUntil } from "./filter";

const execution = (name: string, minute: number, status = "SUCCEEDED") =>
  ({ arn: name, name, status, started: `2026-12-24T02:${String(minute).padStart(2, "0")}:00Z`, redrives: 0 }) as unknown as Execution;
const filter = (change: object) => ({ statuses: [], hours: 24, tasks: "all", search: "", ...change }) as unknown as Filter;
const step = (name: string, failed: number) =>
  ({ step: name, counts: { succeeded: 1, failed, aborted: 0, running: 0, started: 0 } }) as StepTasks;

test("filters by status and name", () => {
  const e = execution("Nightly-1", 0, "FAILED");
  expect(matches(e, filter({}))).toBe(true);
  expect(matches(e, filter({ statuses: ["FAILED", "TIMED_OUT"], search: " nightly " }))).toBe(true);
  expect(matches(e, filter({ statuses: ["RUNNING", "TIMED_OUT"] }))).toBe(false);
  expect(matches(e, filter({ search: "hourly" }))).toBe(false);
});

test("finds every word in the name or the input", () => {
  const e = execution("Nightly-1", 0, "FAILED");
  const input = '{ "region": "eu west", "day": 5 }';
  expect(matches(e, filter({ search: "NIGHTLY Eu" }), input)).toBe(true);
  expect(matches(e, filter({ search: '"day": 5' }), input)).toBe(true);
  expect(matches(e, filter({ search: "nightly us" }), input)).toBe(false);
  expect(matches(e, filter({ search: "eu", statuses: ["RUNNING"] }), input)).toBe(false);
});

test("asks for an input only if the name does not decide", () => {
  const e = execution("Nightly-1", 0, "FAILED");
  expect(needsInput(e, filter({}))).toBe(false);
  expect(needsInput(e, filter({ search: "night" }))).toBe(false);
  expect(needsInput(e, filter({ search: "night eu" }))).toBe(true);
  expect(needsInput(e, filter({ search: "eu", statuses: ["RUNNING"] }))).toBe(false);
});

test("merges pages without duplicates", () => {
  const list = [execution("b", 2, "RUNNING"), execution("a", 1), execution("old", 0)];
  const merged = merge(list, [execution("c", 3), execution("b", 2)], new Date("2026-12-24T02:01:00Z").getTime());
  expect(merged.map((e) => `${e.name} ${e.status}`)).toEqual(["c SUCCEEDED", "b SUCCEEDED", "a SUCCEEDED"]);
});

test("reloads until the oldest running execution", () => {
  const list = [execution("c", 3, "RUNNING"), execution("b", 2, "RUNNING"), execution("a", 1)];
  expect(reloadUntil(list)).toBe(new Date("2026-12-24T02:02:00Z").getTime());
  expect(reloadUntil([execution("a", 1)])).toBe(Infinity);
});

test("prefers failed steps and keeps their order", () => {
  const steps = [step("a", 0), step("b", 0), step("c", 0), step("d", 2)];
  expect(important(steps, 3).map((s) => s.step)).toEqual(["a", "b", "d"]);
});

test("covers a chosen period including its last minute", () => {
  const now = new Date("2026-12-24T12:00:00Z").getTime();
  expect(period(filter({ hours: 2 }), now)).toEqual({ since: now - 7_200_000 });
  const chosen = filter({ from: "2026-12-20T08:00:00Z", to: "2026-12-20T09:00:00Z" });
  const { since, until } = period(chosen, now);
  expect([new Date(since).toISOString(), new Date(until!).toISOString()]).toEqual([
    "2026-12-20T08:00:00.000Z",
    "2026-12-20T09:00:59.999Z",
  ]);
});
