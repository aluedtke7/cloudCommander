import { beforeEach, expect, test, vi } from "vitest";

const stored = new Map<string, string>();
const load = async () => {
  vi.resetModules();
  return import("./autoQueries.svelte");
};

beforeEach(() => {
  stored.clear();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => stored.set(key, value),
  });
});

test("remembers which queries run on their own", async () => {
  const { autoQueries, queryId } = await load();
  const widget = { region: "eu-central-1", query: "fields @message" };
  const [dev, prod] = [queryId("dev", "orders", widget), queryId("prod", "orders", widget)];
  autoQueries.set(dev, true);
  expect([autoQueries.has(dev), autoQueries.has(prod)]).toEqual([true, false]);
  expect(autoQueries.has(queryId("dev", "orders", { ...widget, query: "fields @timestamp" }))).toBe(false);
  expect((await load()).autoQueries.has(dev)).toBe(true); // after a restart
  autoQueries.set(dev, false);
  expect((await load()).autoQueries.has(dev)).toBe(false);
});

test("keeps what another window has chosen", async () => {
  const { autoQueries: first } = await load();
  const { autoQueries: second } = await load();
  first.set("a", true);
  second.set("b", true);
  expect([second.has("a"), second.has("b")]).toEqual([true, true]);
  second.set("a", false);
  first.reload();
  expect([first.has("a"), first.has("b")]).toEqual([false, true]);
});

test("ignores what it cannot read", async () => {
  for (const text of ["", "x", "{}", "null", "[1]"]) {
    stored.set("query.auto", text);
    expect((await load()).autoQueries.has("a")).toBe(false);
  }
});
