import { expect, test } from "vitest";
import { compare, condense, sideBySide, type Row, pretty as prettyJson } from "./compare";
import { readJson } from "./json";

const lines = (rows: Row[], side: "left" | "right") => rows.flatMap((r) => (r[side] ? [r[side].text] : []));
const pretty = (value: unknown) => JSON.stringify(value, null, 2).split("\n");
const run = (a: unknown, b: unknown) => compare(readJson(JSON.stringify(a)), readJson(JSON.stringify(b)));

const before = { day: "2026-12-24", batch: { rows: 5, max: 100 }, container: { cpu: "1024", memory: "2048" }, targets: ["eu", "us"], empty: {} };
const after = { day: "2026-12-25", batch: { rows: 5, max: 100 }, container: { cpu: "1024", memory: "4096", zip: "zstd" }, targets: ["eu", "us"], empty: {} };

test("lists a single value like JSON.stringify", () => {
  const { rows, differences } = compare(readJson(JSON.stringify(before)));
  expect(lines(rows, "left")).toEqual(pretty(before));
  expect([differences, lines(rows, "right")]).toEqual([[], []]);
  expect(rows.map((r) => r.left!.line)).toEqual(rows.map((_, i) => i + 1));
});

test("finds changed and added values", () => {
  const { rows, differences } = run(before, after);
  expect(differences.map(({ path, left, right }) => [path, left, right])).toEqual([
    ["day", '"2026-12-24"', '"2026-12-25"'],
    ["container.memory", '"2048"', '"4096"'],
    ["container.zip", undefined, '"zstd"'],
  ]);
  expect(lines(rows, "left")).toEqual(pretty(before));
  expect(lines(rows, "right")).toEqual(pretty(after));
  for (const d of differences) expect(rows[d.row].change).toBeDefined();
});

test("the order of keys makes no difference", () => {
  expect(run({ a: 1, b: { c: 2, d: 3 } }, { b: { d: 3, c: 2 }, a: 1 }).differences).toEqual([]);
});

test("an insertion does not change the rest of a list", () => {
  expect(run([1, 2, 3], [1, 9, 2, 3]).differences.map((d) => [d.path, d.left, d.right])).toEqual([["[1]", undefined, "9"]]);
  expect(run([1, 1], [1]).differences).toHaveLength(1);
  const { rows } = run({ list: [{ a: 1 }, 2] }, { list: [{ a: 1 }] });
  expect(lines(rows, "right")).toEqual(pretty({ list: [{ a: 1 }] }));
});

test("compares values of different kinds", () => {
  for (const [a, b] of [[{ a: {} }, { a: { b: 1 } }], [{ a: [1] }, { a: { b: 1 } }], [{ a: null }, { a: [] }], [1, { a: 1 }]]) {
    const { rows, differences } = run(a, b);
    expect(differences).toHaveLength(1);
    expect([lines(rows, "left"), lines(rows, "right")]).toEqual([pretty(a), pretty(b)]);
  }
});

test("writes paths that can be read", () => {
  const path = (a: unknown, b: unknown) => run(a, b).differences[0].path;
  expect(path({ a: [{ b: 1 }] }, { a: [{ b: 2 }] })).toBe("a[0].b");
  expect(path({ "x y": { z: 1 } }, { "x y": { z: 2 } })).toBe('["x y"].z');
  expect(path(1, 2)).toBe("");
});

test("keeps long numbers exact", () => {
  const { differences } = compare(readJson('{"id":12345678901234567890}'), readJson('{"id":12345678901234567891}'));
  expect(differences[0]).toMatchObject({ left: "12345678901234567890", right: "12345678901234567891" });
});

test("shows text that is no JSON", () => {
  expect(lines(compare(readJson("Error: no")).rows, "left")).toEqual(['"Error: no"']);
});

test("leaves out equal rows", () => {
  const long = Object.fromEntries(Array.from({ length: 20 }, (_, i) => [`k${i}`, i]));
  const shown = condense(run(long, { ...long, k10: "x" }).rows);
  expect(shown.map((s) => ("skipped" in s ? s.skipped : s.path))).toEqual([9, "k8", "k9", "k10", "k11", "k12", 8]);
  expect(condense(run(long, long).rows)).toEqual([{ skipped: 22 }]);
});

test("shows a value whose counterpart is missing on its own side", () => {
  expect(sideBySide(undefined, { a: 1 }).rows.map((r) => [r.left, r.right?.text, r.change])).toEqual([
    [undefined, "{", undefined],
    [undefined, '  "a": 1', undefined],
    [undefined, "}", undefined],
  ]);
  expect(sideBySide({ a: 1 }).differences).toEqual([]);
  expect(sideBySide()).toEqual({ rows: [], differences: [] });
});

test("finds fields named like members of every object", () => {
  expect(run({ a: 1 }, { a: 1, constructor: "x" }).differences.map((d) => [d.path, d.left, d.right])).toEqual([
    ["constructor", undefined, '"x"'],
  ]);
  expect(run({ toString: 1 }, { valueOf: 1 }).differences).toHaveLength(2);
  expect(run([{ toString: 1 }], [{ valueOf: 1 }]).differences).toHaveLength(2);
});

test("writes JSON over several lines without changing it", () => {
  const text = '{"id":12345678901234567890,"list":[1,{"a":null}],"empty":{}}';
  expect(prettyJson(text)).toContain("12345678901234567890");
  expect(JSON.parse(prettyJson(text))).toEqual(JSON.parse(text));
  expect(prettyJson(text).split("\n").length).toBeGreaterThan(5);
  expect(prettyJson("{no")).toBe("{no");
  expect(prettyJson('"text"')).toBe('"text"');
});
