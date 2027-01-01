import { beforeEach, expect, test, vi } from "vitest";
import type { Details, Query } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";

const mock = vi.hoisted(() => ({ Items: vi.fn(), RecentQueries: vi.fn(), RememberQuery: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb", async (original) => ({ ...(await original<object>()), Service: mock }));
vi.mock("../lib/preferences.svelte", () => ({ t: (key: string) => key }));
const { ItemSearch, searchOf } = await import("./itemSearch.svelte");

const details = { table: { name: "orders", keys: { partition: [{ name: "id", type: "S" }], sort: null } }, indexes: null } as unknown as Details;
const last = { table: "orders", index: "", scan: false, keys: [{ name: "id", type: "S", operator: "=", value: "1", to: "" }], filters: [], descending: false } as unknown as Query;

beforeEach(() => {
  vi.resetAllMocks();
  mock.RecentQueries.mockResolvedValue([last]);
  mock.RememberQuery.mockResolvedValue([last]);
});

test("reads page by page, and only when asked", async () => {
  const search = new ItemSearch("dev", "orders");
  await search.begin(details);
  expect(search.draft?.keys?.[0].value).toBe("1");
  expect(mock.Items).not.toHaveBeenCalled();
  mock.Items.mockResolvedValueOnce({ items: ['{"id":{"S":"1"}}'], read: 10, units: 1.5, next: "n" });
  await search.run(1);
  expect(search).toMatchObject({ items: [{ id: { S: "1" } }], read: 10, units: 1.5, next: "n" });
  search.draft!.keys![0].value = "2"; // the next page still belongs to the first query
  mock.Items.mockRejectedValueOnce(new Error("slow down"));
  await search.more();
  expect(search).toMatchObject({ error: "slow down", read: 10, next: "n" });
  mock.Items.mockResolvedValueOnce({ items: null, read: 5, units: 0.5, next: "" });
  await search.more();
  expect(mock.Items).toHaveBeenLastCalledWith("dev", expect.objectContaining({ keys: [expect.objectContaining({ value: "1" })] }), "n");
  expect(search).toMatchObject({ error: "", read: 15, units: 2, next: "" });
  expect(search.items).toHaveLength(1);
});

test("finds items even if it cannot remember the query", async () => {
  mock.RememberQuery.mockRejectedValue(new Error("disk full"));
  mock.Items.mockResolvedValue({ items: [], read: 0, units: 0, next: "" });
  const search = new ItemSearch("dev", "orders");
  await search.begin(details);
  await search.run(1);
  expect(search).toMatchObject({ error: "", savingError: "disk full" });
});

test("keeps what was found for a pane, but not for another account", () => {
  const pane = {};
  const stage = { id: "dev", accountId: "111122223333", region: "eu-central-1" } as Stage;
  expect(searchOf(pane, stage, "orders")).toBe(searchOf(pane, { ...stage }, "orders"));
  expect(searchOf(pane, stage, "orders")).not.toBe(searchOf({}, stage, "orders"));
  expect(searchOf(pane, stage, "orders")).not.toBe(searchOf(pane, { ...stage, accountId: "444455556666" }, "orders"));
});

test("fits a form that was left to the indexes there are", async () => {
  const keys = { partition: [{ name: "customer", type: "S" }], sort: null };
  const search = new ItemSearch("dev", "orders");
  mock.RecentQueries.mockResolvedValue([]);
  await search.begin({ ...details, indexes: [{ name: "by-customer", kind: "global", keys }] } as unknown as Details);
  search.draft = { ...search.draft!, index: "by-customer", filters: [{ name: "status", type: "", operator: "=", value: "x", to: "" }] as Query["filters"] };
  await search.begin(details);
  expect(search.draft).toMatchObject({ index: "", keys: [{ name: "id" }], filters: [{ name: "status" }] });
});

test("remembers which items are complete until the next query", async () => {
  mock.Items.mockResolvedValue({ items: ['{"id":{"S":"1"}}'], read: 1, units: 0.5, next: "" });
  const search = new ItemSearch("dev", "orders");
  await search.begin(details);
  await search.run(1);
  search.complete(0, '{"id":{"S":"1"},"total":{"N":"2"}}');
  expect(search).toMatchObject({ completed: [0], items: [{ total: { N: "2" } }] });
  await search.run(1);
  expect(search.completed).toEqual([]);
});

test("takes a deleted item off the list", async () => {
  mock.Items.mockResolvedValue({ items: ["a", "b", "c"].map((id) => `{"id":{"S":"${id}"}}`), read: 3, units: 0.5, next: "" });
  const search = new ItemSearch("dev", "orders");
  await search.begin(details);
  await search.run(1);
  for (const index of [0, 1, 2]) search.complete(index, JSON.stringify(search.items[index]));
  search.chosen = 1;
  search.remove(1);
  expect(search).toMatchObject({ items: [{ id: { S: "a" } }, { id: { S: "c" } }], completed: [0, 1], chosen: undefined });
});
