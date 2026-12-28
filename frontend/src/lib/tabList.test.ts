import { expect, test, vi } from "vitest";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { bestTabs, findTabs, groupTabs, type TabEntry } from "./tabList";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({ Kind: {} }));

const [dev, prod] = ["dev", "prod"].map((id) => ({ id, name: id.toUpperCase() }) as Stage);
const entry = (title: string, note: string, ...stages: Stage[]) => ({ title, note, stages }) as TabEntry;
const all = [entry("order-api", "Service", prod), entry("Orders", "order-api, order-db", dev, prod), entry("order-api", "ECR-Repository", dev), entry("Costs", "Dashboard"), entry("bastion", "EC2", prod)];
const titles = (entries: TabEntry[]) => entries.map((e) => `${e.title} ${e.note}`);

test("finds tabs by title, what they show and stage", () => {
  expect(titles(findTabs(all, "API"))).toEqual(["order-api Service", "Orders order-api, order-db", "order-api ECR-Repository"]);
  expect(titles(findTabs(all, "prod service"))).toEqual(["order-api Service"]);
  expect(findTabs(all, " ")).toHaveLength(5);
  expect(findTabs(all, "nothing")).toEqual([]);
});

test("groups tabs by stage, then those of several and of none", () => {
  expect(groupTabs(all, [dev, prod]).map((g) => [g.key, ...g.entries.map((e) => e.title)])).toEqual([
    ["dev", "order-api"],
    ["prod", "order-api", "bastion"],
    ["several", "Orders"],
    ["none", "Costs"],
  ]);
});

test("puts the best titles first, and also finds the current tab", () => {
  const tabs = [entry("Orders", "order-api", dev, prod), entry("order-api", "Service", dev), entry("order-api", "Service", prod)].map((e, id) => ({ ...e, tab: { id } }) as TabEntry);
  const found = (query: string, current: number) => bestTabs(tabs, query, tabs[current].tab).map((e) => e.tab.id);
  expect(found("order-api", 1)).toEqual([2, 1, 0]);
  expect(found("orders", 0)).toEqual([0]);
  // The note of the others has the word as well, but the title counts more.
  const named = [entry("Costs", "my orders", dev), entry("All my orders", "order-api", dev)].map((e, id) => ({ ...e, tab: { id } }) as TabEntry);
  expect(bestTabs(named, "my", named[1].tab).map((e) => e.title)).toEqual(["All my orders", "Costs"]);
});
