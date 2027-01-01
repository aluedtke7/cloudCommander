import { expect, test, vi } from "vitest";
import { Operator, type Condition, type Details, type Query } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
import { attributesOf, changedText, draftOf, emptyItem, expiryOf, finished, isPartial, itemJson, itemsJson, keyOf, keyProblem, keyText, lineOf, operatorsOf, partsOf, problemOf, shownKeys, titleOfItem, usedKeys, valueOf, type Attributes } from "./items";

vi.mock("../lib/preferences.svelte", () => ({ t: (key: string) => key }));

const key = (name: string, type = "S") => ({ name, type });
const details = {
  table: { name: "orders", keys: { partition: [key("id")], sort: null } },
  indexes: [
    { name: "by-customer", kind: "global", projection: "KEYS_ONLY", keys: { partition: [key("customer")], sort: [key("year", "N"), key("day")] } },
    { name: "similar", kind: "vector", projection: "ALL", keys: { partition: null, sort: null } },
  ],
} as unknown as Details;
const condition = (name: string, value: string, operator = Operator.Equal, more: Partial<Condition> = {}): Condition => ({ name, type: "S", operator, value, to: "", ...more });

test("writes items as JSON without rounding numbers", () => {
  const item: Attributes = { total: { N: "12345678901234567890.10" }, name: { S: 'a "b"' }, tags: { SS: ["x"] }, none: { NULL: true }, empty: { L: [] }, address: { M: { zip: { N: "1" } } } };
  expect(itemJson(item)).toBe('{\n  "total": 12345678901234567890.10,\n  "name": "a \\"b\\"",\n  "tags": [\n    "x"\n  ],\n  "none": null,\n  "empty": [],\n  "address": {\n    "zip": 1\n  }\n}');
  expect(lineOf({ M: item })).toContain('"tags": ["x"]');
  expect(lineOf(item.name)).toBe('a "b"');
  expect(lineOf(undefined)).toBe("");
  expect(lineOf(valueOf(item, "constructor"))).toBe("");
  expect(valueOf(item, "total")).toBe(item.total);
  expect(itemsJson([{ a: { BOOL: false } }, {}])).toBe('[\n  {\n    "a": false\n  },\n  {}\n]\n');
  expect(partsOf(item.tags)).toEqual([["0", { S: "x" }]]);
  expect(partsOf(item.total)).toBeUndefined();
});

test("knows when an item expires", () => {
  expect(expiryOf({ N: "1798761600" })?.toISOString()).toBe("2027-01-01T00:00:00.000Z");
  expect(expiryOf({ S: "1798761600" })).toBeUndefined();
  expect(expiryOf({ N: "1e30" })).toBeUndefined();
});

test("names the attributes of the keys first", () => {
  const items: Attributes[] = [{ note: { S: "" }, id: { S: "1" } }, { customer: { S: "c" }, total: { N: "1" } }];
  expect(attributesOf(items, details, "")).toEqual(["id", "note", "customer", "total"]);
  expect(attributesOf(items, details, "by-customer")).toEqual(["customer", "year", "day", "id", "note", "total"]);
  expect(keyOf(items[0], details)).toEqual({ id: { S: "1" } });
  expect([isPartial(details, ""), isPartial(details, "by-customer")]).toEqual([false, true]);
});

test("takes over what fits from another query", () => {
  const old: Query = { table: "orders", index: "gone", scan: false, keys: [condition("customer", "C-1"), condition("year", "2026")], filters: [condition("status", "FAILED")], descending: true };
  const draft = draftOf(details, "by-customer", old);
  expect(draft.keys!.map((c) => [c.name, c.type, c.value])).toEqual([["customer", "S", "C-1"], ["year", "N", ""], ["day", "S", ""]]); // the year was a text
  expect(draft).toMatchObject({ descending: true, filters: [{ name: "status" }] });
  expect(draftOf(details, "gone", old)).toMatchObject({ index: "", keys: [{ name: "id", value: "" }] });
  expect(draftOf(details, "similar").index).toBe("");
});

test("only sends the keys that count", () => {
  const draft = draftOf(details, "by-customer");
  expect([usedKeys(draft, 1), shownKeys(draft, 1)]).toEqual([1, 2]);
  expect(problemOf(draft, 1)).toBe("items.problem.value");
  draft.keys![0].value = "C-1";
  draft.keys![2].value = "left from before";
  expect(finished(draft, 1).keys).toHaveLength(1);
  draft.keys![1].value = "soon";
  expect(problemOf(draft, 1)).toBe("items.problem.number");
  draft.keys![1].value = "2026";
  expect([usedKeys(draft, 1), shownKeys(draft, 1), problemOf(draft, 1)]).toEqual([3, 3, ""]);
  draft.keys![1].operator = Operator.Less; // nothing can follow
  expect([usedKeys(draft, 1), shownKeys(draft, 1)]).toEqual([2, 2]);
  draft.keys![1].operator = Operator.Between;
  expect(problemOf(draft, 1)).toBe("items.problem.value");
});

test("needs no keys for a scan, but attributes for filters", () => {
  const scan: Query = { ...draftOf(details, ""), scan: true, descending: true };
  expect(problemOf(scan, 1)).toBe("");
  expect(finished(scan, 1)).toMatchObject({ keys: [], descending: false });
  expect(problemOf({ ...scan, filters: [condition("address.", "x")] }, 1)).toBe("items.problem.filter");
  expect(finished({ ...scan, filters: [condition(" a ", "x", Operator.Exists)] }, 1).filters).toMatchObject([{ name: "a", value: "" }]);
  expect(operatorsOf(key("n", "N"))).not.toContain(Operator.BeginsWith);
});

test("checks the key of a written item", () => {
  const table = { table: { name: "o", keys: { partition: [key("id")], sort: [key("at", "N")] } } } as unknown as Details;
  expect(emptyItem(table)).toEqual({ id: { S: "" }, at: { N: "0" } });
  const item: Attributes = { id: { S: "1" }, at: { N: "5" }, x: { S: "" } };
  expect([titleOfItem(item, table), keyText(keyOf(item, table))]).toEqual(["1, 5", "id = 1, at = 5"]);
  expect(keyProblem(item, table)).toBe("");
  expect(keyProblem(item, table, { ...item, x: { N: "1" } })).toBe("");
  expect(keyProblem(emptyItem(table), table)).toBe("items.problem.value");
  expect(keyProblem({ id: { S: "1" } }, table)).toBe("items.problem.value");
  expect(keyProblem({ ...item, at: { S: "5" } }, table)).toBe("items.problem.type");
  expect(keyProblem({ ...item, at: { N: "6" } }, table, item)).toBe("items.problem.key");
});

test("names types only where they tell something", () => {
  expect(changedText({ S: "a" }, { S: "b" })).toEqual(["a", "b"]);
  expect(changedText({ S: "5" }, { N: "5" })).toEqual(["5 (items.type.S)", "5 (items.type.N)"]);
  expect(changedText(undefined, { SS: ["a"] })).toEqual(["–", '["a"] (items.type.SS)']);
});
