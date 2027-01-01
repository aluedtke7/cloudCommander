import { beforeEach, expect, test, vi } from "vitest";
import type { AccessLog, StageName } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway";
import { RequestList } from "./requestList.svelte";

const aws = vi.hoisted(() => ({ Requests: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway", () => ({ Service: aws }));

const now = Date.parse("2026-12-31T12:00:00Z");
const at = (secondsAgo: number) => new Date(now - secondsAgo * 1000).toISOString();
const request = (id: string, secondsAgo: number) => ({ id, logged: at(secondsAgo) });
const answer = (requests: object[], before: string | null = null, rest = {}) => Object.assign(Promise.resolve({ requests, before, unreadable: 0, missing: false, ...rest }), { cancel: vi.fn() });
const after = vi.fn((_: number, _next: () => void) => () => {});
const hours = { hours: 3, from: null, to: null };
const all = { kind: "all", search: "" } as never;
const create = () => new RequestList("dev", {} as StageName, {} as AccessLog, { after });
const ids = (list: RequestList) => list.all.map((r) => r.id);

beforeEach(() => {
  vi.useFakeTimers({ now });
  aws.Requests.mockReset();
  after.mockClear();
});

test("loads older ones, without those that come again", async () => {
  const list = create();
  aws.Requests.mockReturnValueOnce(answer([request("c", 1), request("b", 2)], at(2), { unreadable: 1 })).mockReturnValueOnce(answer([request("b", 2), request("a", 3)], null, { unreadable: 2 }));
  await list.reload(all, hours);
  expect([ids(list), list.more]).toEqual([["c", "b"], true]);
  await list.loadMore();
  expect([ids(list), list.more, list.unreadable]).toEqual([["c", "b", "a"], false, 3]);
  expect(aws.Requests.mock.calls[1].slice(4)).toEqual([at(3 * 3600), at(2)]);
  await list.loadMore();
  expect(aws.Requests).toHaveBeenCalledTimes(2);
});

test("adds new ones and forgets those that are too old", async () => {
  const list = create();
  aws.Requests.mockReturnValueOnce(answer([request("b", 5), request("a", 3 * 3600 - 10)])).mockReturnValueOnce(answer([request("c", -20), request("b", 5)]));
  await list.reload(all, hours);
  vi.setSystemTime(now + 30_000);
  await list.refresh();
  expect(ids(list)).toEqual(["c", "b"]);
  expect(aws.Requests.mock.calls[1][4]).toBe(at(60)); // entries may arrive late
});

test("does not begin a search anew that has found nothing", async () => {
  const list = create();
  aws.Requests.mockReturnValueOnce(answer([], at(100))).mockReturnValueOnce(answer([], at(200))).mockReturnValueOnce(answer([]));
  await list.reload(all, hours);
  await list.loadMore();
  vi.setSystemTime(now + 60_000);
  await list.refresh();
  expect(aws.Requests.mock.calls[2][4]).toBe(at(60)); // only new ones
  aws.Requests.mockReturnValueOnce(answer([request("a", 300)]));
  await list.loadMore();
  expect(aws.Requests.mock.calls[3][5]).toBe(at(200));
  expect(ids(list)).toEqual(["a"]);
});

test("compares times of different zones", async () => {
  const list = create();
  const inNewYork = { id: "a", logged: "2026-12-31T06:00:00-05:00" }; // an hour ago
  aws.Requests.mockReturnValueOnce(answer([inNewYork])).mockReturnValueOnce(answer([]));
  await list.reload(all, hours);
  await list.refresh();
  expect(ids(list)).toEqual(["a"]);
});

test("begins anew rather than leave a gap", async () => {
  const list = create();
  aws.Requests.mockReturnValueOnce(answer([request("old", 600)]));
  await list.reload(all, hours);
  aws.Requests.mockImplementation((...args) => answer([request(`new ${args[5]}`, 1)], at(aws.Requests.mock.calls.length)));
  await list.refresh();
  expect(ids(list)).not.toContain("old");
  expect(list.more).toBe(true);
});

test("keeps what it has after an error, and tries again", async () => {
  const list = create();
  aws.Requests.mockReturnValueOnce(answer([request("a", 5)])).mockReturnValueOnce(Object.assign(Promise.reject(new Error("denied")), { cancel: vi.fn() }));
  await list.reload(all, hours);
  await list.refresh();
  expect([ids(list), list.error, list.loading]).toEqual([["a"], "denied", false]);
  expect(after).toHaveBeenCalledTimes(2);
});

test("does not ask again about a period that is over", async () => {
  aws.Requests.mockReturnValue(answer([request("a", 7200)]));
  await create().reload(all, { hours: 3, from: at(9000), to: at(7000) });
  expect(after).not.toHaveBeenCalled();
});
