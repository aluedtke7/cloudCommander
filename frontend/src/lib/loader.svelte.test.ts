import type { CancellablePromise } from "@wailsio/runtime";
import { expect, test, vi } from "vitest";
import { Loader } from "./loader.svelte";

function request<T>() {
  const { promise, resolve, reject } = Promise.withResolvers<T>();
  const cancel = vi.fn();
  return { call: Object.assign(promise, { cancel }) as unknown as CancellablePromise<T>, cancel, resolve, reject };
}

test("shows the answer to the latest request only", async () => {
  const loader = new Loader<string>();
  const [first, second] = [request<string>(), request<string>()];
  const loads = [loader.load(first.call), loader.load(second.call)];
  expect(first.cancel).toHaveBeenCalled();
  second.resolve("new");
  first.resolve("old");
  await Promise.all(loads);
  expect([loader.value, loader.loading, loader.error]).toEqual(["new", false, ""]);
});

test("keeps the old value only if asked to", async () => {
  const loader = new Loader<string>();
  const [first, second, third] = [request<string>(), request<string>(), request<string>()];
  first.resolve("a");
  await loader.load(first.call);
  const refresh = loader.load(second.call, true);
  expect([loader.value, loader.loading]).toEqual(["a", true]);
  second.reject(new Error("no"));
  await refresh;
  expect([loader.value, loader.error]).toEqual(["a", "no"]);
  void loader.load(third.call);
  expect([loader.value, loader.error]).toEqual([undefined, ""]);
  loader.cancel();
  expect(loader.loading).toBe(false);
});
