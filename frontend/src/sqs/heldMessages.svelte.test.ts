import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { HeldMessages } from "./heldMessages.svelte";

const mock = vi.hoisted(() => ({ Receive: vi.fn(), Release: vi.fn(), Delete: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs", () => ({ Service: mock }));

const url = "https://sqs.eu-central-1.amazonaws.com/111122223333/orders";
const batch = (seconds: number, ...ids: string[]) => ({
  until: new Date(Date.now() + seconds * 1000).toISOString(),
  messages: ids.map((id) => ({ id, receipt: `${id}@${Date.now()}`, body: "{}", receives: 1 })),
});
const ids = (held: HeldMessages) => held.all.map((m) => m.id);

beforeEach(() => {
  vi.useFakeTimers({ now: 0 });
  vi.stubGlobal("window", globalThis);
  for (const call of Object.values(mock)) call.mockReset();
  mock.Release.mockResolvedValue(undefined);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

async function holding(...names: string[]) {
  const held = new HeldMessages("dev", url);
  mock.Receive.mockResolvedValueOnce(batch(60, ...names));
  await held.receive(false);
  return held;
}

test("collects messages and replaces those that come again", async () => {
  const held = await holding("a", "b");
  vi.advanceTimersByTime(61_000);
  expect(held.all.some((m) => held.isReserved(m))).toBe(false);
  mock.Receive.mockResolvedValueOnce(batch(60, "a", "c"));
  await held.receive(false);
  expect(ids(held)).toEqual(["b", "a", "c"]);
  expect(held.all.map((m) => held.isReserved(m))).toEqual([false, true, true]);
  mock.Receive.mockResolvedValueOnce(batch(60));
  await held.receive(true);
  expect(mock.Receive).toHaveBeenLastCalledWith("dev", url, true);
  expect([held.exhausted, ids(held).length]).toEqual([true, 3]);
});

test("keeps the messages if receiving fails", async () => {
  const held = await holding("a");
  mock.Receive.mockRejectedValueOnce(new Error("denied"));
  await held.receive(false);
  expect([held.error, held.loading, ids(held)]).toEqual(["denied", false, ["a"]]);
});

test("only deletes what is ticked and reserved", async () => {
  const held = await holding("a", "b", "c");
  held.toggle("a");
  held.toggle("b");
  held.toggle("c");
  held.toggle("c");
  expect(held.deletable.map((m) => m.id)).toEqual(["a", "b"]);
  mock.Delete.mockResolvedValueOnce({ deleted: ["a"], error: "expired" });
  await expect(held.delete(held.deletable, "orders", "too late")).rejects.toThrow("expired");
  expect(mock.Delete).toHaveBeenCalledWith("dev", url, "orders", [{ id: "a", receipt: "a@0" }, { id: "b", receipt: "b@0" }]);
  expect([ids(held), held.ticked]).toEqual([["b", "c"], ["b"]]);
  const asked = held.deletable;
  vi.advanceTimersByTime(60_000);
  expect(held.deletable).toEqual([]);
  await expect(held.delete(asked, "orders", "too late")).rejects.toThrow("too late");
  expect(mock.Delete).toHaveBeenCalledTimes(1);
});

test("releases messages", async () => {
  const held = await holding("a", "b");
  await held.release([held.all[0]]);
  expect(mock.Release).toHaveBeenCalledWith("dev", url, ["a@0"]);
  expect(held.all.map((m) => held.isReserved(m))).toEqual([false, true]);
  held.close();
  expect(mock.Release).toHaveBeenLastCalledWith("dev", url, ["b@0"]);
});

test("does not count on messages after a failed release", async () => {
  const held = await holding("a", "b");
  mock.Release.mockRejectedValueOnce(new Error("denied"));
  await expect(held.release()).rejects.toThrow("denied");
  expect(held.all.some((m) => held.isReserved(m))).toBe(false);
});

test("shows a message that is delivered twice at once only once", async () => {
  expect(ids(await holding("a", "b", "a"))).toEqual(["a", "b"]);
});

test("forgets everything after the queue was purged", async () => {
  const held = await holding("a");
  mock.Receive.mockResolvedValueOnce(batch(60));
  await held.receive(false);
  held.clear();
  expect([held.all, held.exhausted]).toEqual([[], false]);
});

test("lets go of messages that arrive after the view has closed", async () => {
  const held = new HeldMessages("dev", url);
  let answer = (_: unknown) => {};
  mock.Receive.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
  const receiving = held.receive(false);
  held.close();
  expect(mock.Release).not.toHaveBeenCalled();
  answer(batch(60, "a"));
  await receiving;
  expect(mock.Release).toHaveBeenCalledWith("dev", url, ["a@0"]);
  expect(vi.getTimerCount()).toBe(0);
});
