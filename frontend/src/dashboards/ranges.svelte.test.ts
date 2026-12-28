import { beforeEach, expect, test, vi } from "vitest";
import type { Tab } from "../lib/workspace.svelte";

const mock = vi.hoisted(() => ({ Range: vi.fn(), SaveRange: vi.fn(() => Promise.resolve()) }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards", () => ({ Service: mock }));

const saved: Record<string, number> = { dev: 3, prod: 168 };
const tabWith = (...stages: string[]) => ({ panes: stages.map((stageId) => ({ navigation: { current: { stageId, view: "dashboard", dashboard: "d" } } })) }) as unknown as Tab;

beforeEach(() => {
  vi.resetModules();
  vi.stubGlobal("window", globalThis);
  mock.Range.mockImplementation((stageId: string) => Promise.resolve({ hours: saved[stageId], from: null, to: null }));
});

test("dashboards next to each other show the period of the first one", async () => {
  const { changeRange, loadRange, rangeOf } = await import("./ranges.svelte");
  const tab = tabWith("dev", "prod");
  await Promise.all([loadRange(tab, "dev"), loadRange(tab, "prod")]);
  expect([rangeOf("dev").value?.hours, rangeOf("prod").value?.hours]).toEqual([3, 3]);
  changeRange(tab, { hours: 24, from: null, to: null });
  expect([rangeOf("dev").value?.hours, rangeOf("prod").value?.hours]).toEqual([24, 24]);
});

test("a dashboard on its own keeps the period of its stage", async () => {
  const { loadRange, rangeOf } = await import("./ranges.svelte");
  await loadRange(tabWith("prod"), "prod");
  expect(rangeOf("prod").value?.hours).toBe(168);
});
