import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { LogLines } from "./logLines.svelte";

const aws = vi.hoisted(() => ({ LogSources: vi.fn(), Latest: vi.fn(), NewerThan: vi.fn(), OlderThan: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/logs", () => ({ Service: aws }));

const answer = <T>(value: T) => Object.assign(Promise.resolve(value), { cancel: vi.fn() });
const failure = (text: string) => Object.assign(Promise.reject(new Error(text)), { cancel: vi.fn() });
const source = (container: string, problem = "") => ({ task: "t", container, region: "", group: "g", stream: container, problem });
const page = (times: number[], change: object = {}) => ({
  lines: times.map((n) => ({ time: new Date(n).toISOString(), message: String(n) })),
  older: "o",
  newer: "n",
  complete: false,
  missing: false,
  ...change,
});
const pane = {
  after(milliseconds: number, run: () => void) {
    const timer = setTimeout(run, milliseconds);
    return () => clearTimeout(timer);
  },
};
const shown = (logs: LogLines) => logs.lines.map((l) => l.message);

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("window", globalThis);
  vi.stubGlobal("document", { hidden: false });
  aws.LogSources.mockImplementation(() => answer([source("app")]));
  aws.NewerThan.mockImplementation(() => answer(page([], { complete: true })));
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.resetAllMocks();
});

test("follows a running task", async () => {
  aws.Latest.mockImplementation(() => answer(page([1, 2])));
  const logs = new LogLines("dev", aws.LogSources, () => undefined, pane);
  await logs.start();
  expect([shown(logs), logs.loading, logs.hasOlder()]).toEqual([["1", "2"], false, true]);
  aws.NewerThan.mockImplementationOnce(() => answer(page([3], { newer: "n2" })));
  await vi.advanceTimersByTimeAsync(3_000);
  expect(shown(logs)).toEqual(["1", "2", "3"]);
  await vi.advanceTimersByTimeAsync(3_000);
  expect(aws.NewerThan).toHaveBeenLastCalledWith("dev", expect.anything(), "n2");
  logs.stop();
  const calls = aws.NewerThan.mock.calls.length;
  await vi.advanceTimersByTimeAsync(60_000);
  expect(aws.NewerThan).toHaveBeenCalledTimes(calls);
});

test("asks less often while nothing happens", async () => {
  aws.Latest.mockImplementation(() => answer(page([1])));
  const logs = new LogLines("dev", aws.LogSources, () => undefined, pane);
  await logs.start();
  await vi.advanceTimersByTimeAsync(130_000);
  const calls = aws.NewerThan.mock.calls.length;
  await vi.advanceTimersByTimeAsync(60_000);
  expect(aws.NewerThan.mock.calls.length - calls).toBeLessThanOrEqual(4);
  logs.stop();
});

test("stops a minute after the task has ended", async () => {
  aws.Latest.mockImplementation(() => answer(page([1])));
  const ended = new Date();
  const logs = new LogLines("dev", aws.LogSources, () => ended, pane);
  await logs.start();
  expect(logs.following).toBe(true);
  await vi.advanceTimersByTimeAsync(70_000);
  const calls = aws.NewerThan.mock.calls.length;
  await vi.advanceTimersByTimeAsync(60_000);
  expect([aws.NewerThan.mock.calls.length, logs.following]).toEqual([calls, false]);
});

test("waits for a stream that does not exist yet", async () => {
  aws.Latest.mockImplementationOnce(() => answer(page([], { missing: true, older: "", newer: "" })));
  aws.Latest.mockImplementation(() => answer(page([5])));
  const logs = new LogLines("dev", aws.LogSources, () => undefined, pane);
  await logs.start();
  expect(shown(logs)).toEqual([]);
  await vi.advanceTimersByTimeAsync(3_000);
  expect(shown(logs)).toEqual(["5"]);
  logs.stop();
});

test("loads older lines where they reach back the least", async () => {
  aws.LogSources.mockImplementation(() => answer([source("a"), source("silent", "none"), source("b")]));
  aws.Latest.mockImplementation((_stage, stream) => answer(page(stream.name === "a" ? [10, 40] : [30, 50], { older: stream.name })));
  const logs = new LogLines("dev", aws.LogSources, () => undefined, pane);
  await logs.start();
  expect(shown(logs)).toEqual(["10", "30", "40", "50"]);
  expect(logs.lines.map((l) => l.source)).toEqual([0, 2, 0, 2]);
  aws.OlderThan.mockImplementation(() => answer(page([5, 20], { complete: true })));
  await logs.loadOlder();
  expect(aws.OlderThan).toHaveBeenLastCalledWith("dev", expect.objectContaining({ name: "b" }), "b");
  expect(shown(logs)).toEqual(["5", "10", "20", "30", "40", "50"]);
  await logs.loadOlder();
  expect([aws.OlderThan.mock.calls.at(-1)![2], logs.hasOlder()]).toEqual(["a", false]);
  logs.stop();
});

test("goes on after an error", async () => {
  aws.Latest.mockImplementationOnce(() => failure("throttled"));
  aws.Latest.mockImplementation(() => answer(page([1])));
  const logs = new LogLines("dev", aws.LogSources, () => undefined, pane);
  await logs.start();
  expect(logs.error).toBe("throttled");
  await vi.advanceTimersByTimeAsync(15_000);
  expect([logs.error, shown(logs)]).toEqual(["", ["1"]]);
  logs.stop();
});

test("reads a limited number of streams", async () => {
  aws.LogSources.mockImplementation(() => answer(Array.from({ length: 14 }, (_, i) => source(String(i), i === 1 ? "none" : ""))));
  aws.Latest.mockImplementation(() => answer(page([1])));
  const logs = new LogLines("dev", aws.LogSources, () => undefined, pane);
  await logs.start();
  expect(aws.Latest).toHaveBeenCalledTimes(10);
  expect(logs.followed).toEqual([0, 2, 3, 4, 5, 6, 7, 8, 9, 10]);
  logs.stop();
});

test("resuming at once shows no line twice", async () => {
  aws.Latest.mockImplementation(() => answer(page([1])));
  const logs = new LogLines("dev", aws.LogSources, () => undefined, pane);
  await logs.start();
  const slowAnswer = () => Object.assign(new Promise((resolve) => setTimeout(() => resolve(page([2], { newer: "n2", complete: true })), 500)), { cancel: vi.fn() });
  aws.NewerThan.mockImplementationOnce(slowAnswer).mockImplementationOnce(slowAnswer);
  await vi.advanceTimersByTimeAsync(3_100);
  logs.setLive(false);
  logs.setLive(true);
  await vi.advanceTimersByTimeAsync(1_000);
  expect(shown(logs)).toEqual(["1", "2"]);
  const calls = aws.NewerThan.mock.calls.length;
  await vi.advanceTimersByTimeAsync(3_000);
  expect(aws.NewerThan).toHaveBeenCalledTimes(calls + 1);
  logs.stop();
});

test("catches up with a busy stream", async () => {
  aws.Latest.mockImplementation(() => answer(page([1])));
  const logs = new LogLines("dev", aws.LogSources, () => undefined, pane);
  await logs.start();
  aws.NewerThan.mockImplementationOnce(() => answer(page([2]))).mockImplementationOnce(() => answer(page([3])));
  await vi.advanceTimersByTimeAsync(4_100);
  expect(shown(logs)).toEqual(["1", "2", "3"]);
  logs.stop();
});

test("knows for each source whether its beginning is loaded", async () => {
  aws.LogSources.mockImplementation(() => answer([source("app"), source("sidecar")]));
  aws.Latest.mockImplementation((_stage, stream) => answer(page([10, 20], { complete: stream.name === "sidecar" })));
  const logs = new LogLines("dev", aws.LogSources, () => undefined, pane);
  await logs.start();
  expect([logs.hasOlder(), logs.hasOlder(0), logs.hasOlder(1)]).toEqual([true, true, false]);
  await logs.loadOlder(1);
  expect(aws.OlderThan).not.toHaveBeenCalled();
  aws.OlderThan.mockImplementation(() => answer(page([5], { complete: true })));
  await logs.loadOlder(0);
  expect([shown(logs), logs.hasOlder()]).toEqual([["5", "10", "10", "20", "20"], false]);
  logs.stop();
});
