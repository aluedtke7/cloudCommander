import { expect, test, vi } from "vitest";
import { saveTabs } from "./saveTabs";

const mock = vi.hoisted(() => ({ SaveTabs: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander", () => ({ Windows: mock }));

test("sends one state at a time, and the latest one last", async () => {
  let finish = () => {};
  mock.SaveTabs.mockImplementation(() => new Promise<void>((resolve) => (finish = resolve)));
  for (const tabs of ["1", "2", "3"]) saveTabs("main-1", tabs);
  expect(mock.SaveTabs.mock.calls).toEqual([["main-1", "1"]]);
  finish();
  await vi.waitFor(() => expect(mock.SaveTabs.mock.calls.at(-1)).toEqual(["main-1", "3"]));
  expect(mock.SaveTabs).toHaveBeenCalledTimes(2);
  mock.SaveTabs.mockRejectedValue(new Error("no"));
  finish();
  await new Promise((resolve) => setTimeout(resolve));
  await saveTabs("main-1", "4");
  expect(mock.SaveTabs.mock.calls.at(-1)).toEqual(["main-1", "4"]);
});
