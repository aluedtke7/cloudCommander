import { expect, test } from "vitest";
import type { TaskStart, Use, Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
import { taskGroups, usersOf } from "./uses";

const day = (n: number, hour = 0) => new Date(Date.UTC(2026, 11, n, hour)).toISOString();
const version = (number: number, value: string | null) => ({ number, value, secret: value === null, changed: day(number * 5), changedBy: "" }) as Version;
const task = (created: string, started: string | null = created): TaskStart => ({ created, started });

const versions = [version(3, "40"), version(2, "20"), version(1, "40")];
const groups = (tasks: TaskStart[], all = versions, current = all[0] ?? versions[0]) => taskGroups(tasks, current, all).map((g) => `${g.count} ${g.state} ${g.number ?? "-"}`);

test("knows which version a task got", () => {
  expect(groups([task(day(16)), task(day(12)), task(day(15)), task(day(11)), task(day(2))])).toEqual(["2 current 3", "2 old 2", "1 old -"]);
});

test("a version with the same value is not old", () => {
  expect(groups([task(day(7))])).toEqual(["1 current 1"]);
  expect(groups([task(day(7))], [version(2, null), version(1, null)])).toEqual(["1 old 1"]);
});

test("does not guess if the value has changed while the task was starting", () => {
  expect(groups([task(day(14, 23), day(15, 1))])).toEqual(["1 unclear -"]);
  expect(groups([task(day(14), null), task(day(16), null)])).toEqual(["1 current 3", "1 unclear -"]);
});

test("only knows the current version without the history", () => {
  expect(groups([task(day(16)), task(day(7))], [])).toEqual(["1 current 3", "1 old -"]);
});

test("names everyone who is affected by a change once", () => {
  const use = (name: string, atStart: boolean, selector = "") => ({ name, atStart, selector }) as Use;
  const uses = { uses: [use("api", true), use("api", true), use("validate", false), use("fixed", true, "5")], error: "" };
  expect(usersOf(uses, false)).toEqual({ atStart: ["api"], itself: ["validate"], complete: true });
  expect(usersOf(uses, true).atStart).toEqual(["api", "fixed"]);
  expect(usersOf({ uses: null, error: "denied" }, true)).toEqual({ atStart: [], itself: [], complete: false });
  expect(usersOf(undefined, true).complete).toBe(false);
});
