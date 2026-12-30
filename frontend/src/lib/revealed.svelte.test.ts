import type { CancellablePromise } from "@wailsio/runtime";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { Revealed, revealTime } from "./revealed.svelte";

const answer = (value: Promise<string>) => Object.assign(value, { cancel: vi.fn() }) as unknown as CancellablePromise<string>;

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("window", globalThis);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

test("hides a secret value after a while", async () => {
  const revealed = new Revealed<number, string>();
  await revealed.show(2, answer(Promise.resolve("top secret")));
  expect([revealed.valueOf(2), revealed.valueOf(1), revealed.left]).toEqual(["top secret", undefined, revealTime]);
  vi.advanceTimersByTime((revealTime - 1) * 1000);
  expect([revealed.valueOf(2), revealed.left]).toEqual(["top secret", 1]);
  vi.advanceTimersByTime(1000);
  expect(revealed.shown).toBeUndefined();
});

test("shows an empty value", async () => {
  const revealed = new Revealed<number, string>();
  await revealed.show(1, answer(Promise.resolve("")));
  expect(revealed.valueOf(1)).toBe("");
});

test("shows nothing that arrives after it was closed", async () => {
  const revealed = new Revealed<number, string>();
  const showing = revealed.show(1, answer(Promise.resolve("late")));
  expect(revealed.reading).toBe(1);
  revealed.hide();
  await showing;
  expect([revealed.shown, revealed.reading]).toEqual([undefined, undefined]);
});

test("says why a value cannot be shown", async () => {
  const revealed = new Revealed<number, string>();
  await revealed.show(1, answer(Promise.reject(new Error("denied"))));
  expect([revealed.shown, revealed.reading, revealed.error]).toEqual([undefined, undefined, "denied"]);
});

test("keeps a value that is not secret", async () => {
  const revealed = new Revealed<number, string>();
  await revealed.show(1, answer(Promise.resolve("40")), () => false);
  vi.advanceTimersByTime((revealTime + 1) * 1000);
  expect(revealed.valueOf(1)).toBe("40");
});
