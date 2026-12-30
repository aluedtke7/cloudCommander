import { expect, test } from "vitest";
import type { Details } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
import { taskGroups } from "./uses";

const at = (hour: number) => new Date(Date.UTC(2026, 11, 20, hour)).toISOString();
const details = (current: number | null, previous: number | null | undefined, last: number | null, changed: number | null = null) =>
  ({
    secret: { changed: changed === null ? null : at(changed), rotation: { last: last === null ? null : at(last) } },
    versions: [
      { stages: ["AWSCURRENT"], created: current === null ? null : at(current) },
      ...(previous === undefined ? [] : [{ stages: ["AWSPREVIOUS"], created: previous === null ? null : at(previous) }]),
    ],
  }) as Details;
const states = (d: Details, ...tasks: [number, number | null][]) =>
  tasks.map(([created, started]) => taskGroups([{ created: at(created), started: started === null ? null : at(started) }], d)[0]!.state);

test("knows which tasks started before the value was changed", () => {
  const d = details(10, 2, null, 10);
  expect(states(d, [10, 11], [12, null], [8, 9], [9, 11], [9, null])).toEqual(["current", "current", "old", "unclear", "unclear"]);
  expect(taskGroups([8, 7, 12].map((h) => ({ created: at(h), started: at(h) })), d)).toEqual([
    { state: "current", number: undefined, count: 1 },
    { state: "old", number: undefined, count: 2 },
  ]);
});

test("a rotation makes the new value the current one when it ends", () => {
  expect(states(details(10, 2, 12), [12, 13], [11, 11], [9, 10])).toEqual(["current", "unclear", "old"]);
  // A rotation from before the last change says nothing about it.
  expect(states(details(10, 2, 5, 10), [10, 10], [6, 6])).toEqual(["current", "old"]);
});

test("does not take an old value for the current one if somebody has made a version current by hand", () => {
  // Created by a rotation that got stuck, and promoted later.
  expect(states(details(10, 2, 3, 14), [14, 15], [12, 12], [9, 9])).toEqual(["current", "unclear", "old"]);
});

test("does not guess after an older version was brought back, or without dates", () => {
  for (const d of [details(2, 10, null, 14), details(null, null, null, 14)]) {
    expect(states(d, [14, 15], [12, 12], [1, 1])).toEqual(["current", "unclear", "unclear"]);
  }
  expect(states(details(null, undefined, null), [14, 15])).toEqual(["unclear"]);
});
