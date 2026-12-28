import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { Invocation } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { InvocationList, isKind } from "./invocationList.svelte";

const aws = vi.hoisted(() => ({ Invocations: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda", () => ({
  Service: aws,
  InvocationKind: { InvocationsAll: "all", InvocationsFailed: "failed", InvocationsCold: "cold" },
  Outcome: { OutcomeEnded: "ended", OutcomeFailed: "failed", OutcomeTimeout: "timeout" },
}));

const time = (minute: number) => new Date(Date.UTC(2026, 11, 27, 12, minute)).toISOString();
const run = (requestId: string, minute: number, change: object = {}) => ({ requestId, ended: time(minute), outcome: "ended", init: 0, ...change }) as Invocation;
const answer = (invocations: Invocation[], before: string | null = null) =>
  Object.assign(Promise.resolve({ invocations, before, missing: false }), { cancel: vi.fn() });
let next: (() => void) | undefined;
const pane = { after: (_: number, run: () => void) => ((next = run), () => (next = undefined)) };
const newList = () => new InvocationList("dev", "orders", "/aws/lambda/orders", pane);
const last = (hours: number) => ({ hours, from: null, to: null });
const ids = (list: InvocationList) => list.all.map((i) => i.requestId);

beforeEach(() => {
  vi.useFakeTimers({ now: new Date(time(30)) });
  aws.Invocations.mockReset();
  next = undefined;
});
afterEach(() => vi.useRealTimers());

test("loads older ones on request", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("c", 20), run("b", 15)], time(15)));
  await list.reload(last(1));
  expect(aws.Invocations).toHaveBeenLastCalledWith("dev", "orders", "/aws/lambda/orders", new Date(Date.UTC(2026, 11, 27, 11, 30)).toISOString(), time(30));
  expect(list.more).toBe(true);
  aws.Invocations.mockReturnValueOnce(answer([run("a", 10)]));
  await list.loadMore();
  expect(aws.Invocations.mock.lastCall![4]).toBe(time(15));
  expect([ids(list), list.more]).toEqual([["c", "b", "a"], false]);
});

test("adds new ones, and keeps retries with the same ID apart", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 10)], time(9)));
  await list.reload(last(1));
  aws.Invocations.mockReturnValueOnce(answer([run("a", 12), run("a", 10)]));
  next!();
  await vi.waitFor(() => expect(list.all.map((i) => i.ended)).toEqual([time(12), time(10)]));
  expect(list.more).toBe(true); // the older ones are still missing
});

test("reads all new ones if there are many", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 10)]));
  await list.reload(last(1));
  aws.Invocations.mockReturnValueOnce(answer([run("c", 29)], time(28))).mockReturnValueOnce(answer([run("b", 20)]));
  await list.refresh();
  expect([ids(list), list.more]).toEqual([["c", "b", "a"], false]);
});

test("begins anew if there are too many new ones", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 10)]));
  await list.reload(last(1));
  aws.Invocations.mockImplementation((...args) => answer([run(`new ${args[4]}`, 29)], time(28)));
  await list.refresh();
  expect([ids(list).includes("a"), list.more]).toEqual([false, true]);
});

const failed = (i: Invocation) => i.outcome === "failed";

test("searches older ones for errors", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 29)], time(29)));
  await list.reload(last(1));
  aws.Invocations.mockReturnValueOnce(answer([run("b", 20)], time(20))).mockReturnValueOnce(answer([run("c", 10, { outcome: "failed" })]));
  await list.look(failed);
  expect([ids(list), list.more, list.searching]).toEqual([["a", "b", "c"], false, false]);
});

test("stops a search once it has enough, and goes on when asked", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([], time(29)));
  await list.reload(last(1));
  let page = 0;
  aws.Invocations.mockImplementation(() => (page++, answer(Array.from({ length: 30 }, (_, i) => run(`${page}-${i}`, 20, { outcome: "failed" })), time(20))));
  await list.look(failed);
  expect(list.all.length).toBe(60);
  await list.loadMore();
  expect([list.all.length, list.more, list.searching]).toEqual([120, true, false]);
});

test("goes on with a search after a reload", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 29)], time(29))).mockReturnValueOnce(answer([run("b", 5, { outcome: "failed" })]));
  await Promise.all([list.reload(last(1)), list.look(failed)]);
  expect(ids(list)).toEqual(["a", "b"]);
});

test("the user can stop a search", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 29)], time(29)));
  await list.reload(last(1));
  aws.Invocations.mockReturnValue(Object.assign(new Promise(() => {}), { cancel: vi.fn() }));
  list.look(failed);
  expect(list.searching).toBe(true);
  list.pause();
  expect([ids(list), list.searching, list.loading, list.more, !!next]).toEqual([["a"], false, false, true, true]);
});

test("a search ends with an error", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 29)], time(29)));
  await list.reload(last(1));
  aws.Invocations.mockReturnValueOnce(Object.assign(Promise.reject(new Error("throttled")), { cancel: vi.fn() }));
  await list.look(failed);
  expect([list.error, list.searching, list.loading, ids(list)]).toEqual(["throttled", false, false, ["a"]]);
});

test("ignores an answer that is no longer wanted", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("old", 10)])).mockReturnValueOnce(answer([run("new", 11)]));
  await Promise.all([list.reload(last(1)), list.reload(last(3))]);
  expect(ids(list)).toEqual(["new"]);
});

test("keeps what it has after an error", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 10)]));
  await list.reload(last(1));
  aws.Invocations.mockReturnValueOnce(Object.assign(Promise.reject(new Error("throttled")), { cancel: vi.fn() }));
  await list.refresh();
  expect([ids(list), list.error, list.loading]).toEqual([["a"], "throttled", false]);
});

test("tells the kinds apart", () => {
  const all = [run("a", 1), run("b", 1, { outcome: "timeout" }), run("c", 1, { init: 600 })];
  expect((["all", "failed", "cold"] as never[]).map((kind) => all.filter((i) => isKind(i, kind)).length)).toEqual([3, 1, 1]);
});

test("drops what is older than the period", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("b", 20), run("a", 0)]));
  await list.reload(last(1));
  vi.setSystemTime(new Date(time(70)));
  aws.Invocations.mockReturnValueOnce(answer([run("c", 65)]));
  await list.refresh();
  expect(ids(list)).toEqual(["c", "b"]);
});

test("searches only until it has found as many as there are", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 29, { outcome: "failed" })], time(29)));
  await list.reload(last(1));
  await list.look(failed, 1);
  expect([aws.Invocations.mock.calls.length, list.more, list.searching]).toEqual([1, true, false]);
  aws.Invocations.mockReturnValueOnce(answer([run("b", 5)]));
  await list.loadMore(); // the user wants to go on
  expect([ids(list), list.more]).toEqual([["a", "b"], false]);
});

test("does not end a search to look for new ones", async () => {
  const list = newList();
  aws.Invocations.mockReturnValueOnce(answer([run("a", 29)], time(29)));
  await list.reload(last(1));
  let arrive!: (page: object) => void;
  const older = Object.assign(new Promise((resolve) => (arrive = resolve)), { cancel: vi.fn() });
  aws.Invocations.mockReturnValueOnce(older);
  const search = list.look(failed);
  await list.refreshIfIdle();
  expect([aws.Invocations.mock.calls.length, older.cancel.mock.calls.length]).toEqual([2, 0]);
  arrive({ invocations: [run("b", 10, { outcome: "failed" })], before: null, missing: false });
  await search;
  expect(ids(list)).toEqual(["a", "b"]);
  aws.Invocations.mockReturnValueOnce(answer([run("new", 30)]));
  await list.refreshIfIdle();
  expect(ids(list)).toEqual(["new", "a", "b"]);
});

test("keeps to a period from – to, and does not wait for new ones once it is over", async () => {
  const list = newList();
  const period = { hours: 1, from: time(5), to: time(15) };
  aws.Invocations.mockReturnValue(answer([run("a", 10)]));
  await list.reload(period);
  expect(aws.Invocations.mock.lastCall!.slice(3)).toEqual([time(5), time(15)]);
  expect(next).toBeUndefined();
  await list.refresh();
  expect(aws.Invocations.mock.lastCall![4]).toBe(time(15));
  await list.reload({ ...period, to: time(40) });
  expect(next).toBeDefined();
});
