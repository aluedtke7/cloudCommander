import { beforeEach, expect, test, vi } from "vitest";
import type { Own } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
import { ownDashboards } from "./own.svelte";

const mock = vi.hoisted(() => ({ Own: vi.fn(), SaveOwn: vi.fn(), listener: (_: unknown) => {} }));
vi.mock("@wailsio/runtime", () => ({ Events: { On: (_: string, listener: (event: unknown) => void) => (mock.listener = listener) } }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({ Kind: {} }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards", () => ({ Service: mock, TileKind: { TileAlarms: "alarms" }, TileView: {} }));

const tile = (id: string, stages = ["dev"]) => ({ id, kind: "alarms", stages, resource: null });
const dashboard = (...tiles: object[]) => ({ id: "1", name: "Orders", hours: 3, tiles }) as unknown as Own;

beforeEach(async () => {
  mock.SaveOwn.mockReset();
  mock.Own.mockResolvedValue([dashboard(tile("a"))]);
  await ownDashboards.load();
  ownDashboards.discard("1");
});

test("keeps what the user changes, and a widget that is added meanwhile", async () => {
  ownDashboards.edit(ownDashboards.find("1")!);
  ownDashboards.change("1", { tiles: [tile("b"), tile("unfinished", [])] as never });
  ownDashboards.change("1", { name: "Mine" });
  mock.listener({ data: [dashboard(tile("a"), tile("added"))] });
  expect(ownDashboards.draftOf("1")?.name).toBe("Mine");
  await ownDashboards.finish("1");
  expect(mock.SaveOwn).toHaveBeenCalledWith({ ...dashboard(tile("b"), tile("added")), name: "Mine" });
  expect(ownDashboards.draftOf("1")).toBeUndefined();
});

test("keeps the draft if it cannot be saved", async () => {
  ownDashboards.edit(ownDashboards.find("1")!);
  mock.SaveOwn.mockRejectedValueOnce(new Error("disk full"));
  await expect(ownDashboards.finish("1")).rejects.toThrow("disk full");
  expect(ownDashboards.draftOf("1")).toBeDefined();
});
