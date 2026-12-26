import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { Source } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/logs";
import { LogSaving } from "./logSaving.svelte";

const mock = vi.hoisted(() => ({ Save: vi.fn(), SaveFile: vi.fn(), Error: vi.fn(() => Promise.resolve("")) }));
vi.mock("@wailsio/runtime", () => ({ Events: { On: vi.fn() }, Dialogs: mock }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/logs", () => ({ Service: mock }));
vi.mock("../lib/preferences.svelte", () => ({ t: (key: string) => key }));

const sources = [{ label: "app" }] as Source[];
let resolve: (lines: number) => void;
let reject: (error: Error) => void;

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("window", globalThis);
  mock.SaveFile.mockResolvedValue("/x.log");
  mock.Save.mockImplementation(() => {
    const promise = new Promise((done, fail) => ([resolve, reject] = [done, fail]));
    return Object.assign(promise, { cancel: () => reject(new Error("cancelled")) });
  });
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});
const settle = () => vi.advanceTimersByTimeAsync(0);

test("shows the result for a while", async () => {
  const saving = new LogSaving();
  saving.save("dev", sources, "job");
  await settle();
  expect(mock.SaveFile).toHaveBeenCalledWith(expect.objectContaining({ Filename: "job.log" }));
  saving.save("dev", sources, "other"); // only one at a time
  await settle();
  expect([saving.running, mock.Save.mock.calls]).toEqual([true, [["dev", sources, "/x.log"]]]);
  resolve(7);
  await settle();
  expect([saving.running, saving.finished]).toEqual([false, 7]);
  await vi.advanceTimersByTimeAsync(6_000);
  expect(saving.finished).toBeUndefined();
});

test("reports failures, but not that the user has cancelled", async () => {
  const saving = new LogSaving();
  saving.save("dev", sources, "job");
  await settle();
  saving.cancel();
  await settle();
  expect([saving.running, mock.Error.mock.calls.length]).toEqual([false, 0]);
  saving.save("dev", sources, "job");
  await settle();
  reject(new Error("AccessDenied"));
  await settle();
  expect(mock.Error).toHaveBeenCalledWith(expect.objectContaining({ Message: "AccessDenied" }));
  expect(saving.running).toBe(false);
});

test("does nothing without a file", async () => {
  mock.SaveFile.mockResolvedValue("");
  const saving = new LogSaving();
  await saving.save("dev", sources, "job");
  expect([saving.running, mock.Save.mock.calls.length]).toEqual([false, 0]);
});
