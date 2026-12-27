import { beforeEach, expect, test, vi } from "vitest";
import type { Function } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { Usages } from "./usages.svelte";

const aws = vi.hoisted(() => ({ Usage: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda", () => ({ Service: aws }));

const f = (arn: string) => ({ arn }) as Function;
let finish: Record<string, (memory: number) => void>;
const asked = () => aws.Usage.mock.calls.map(([, { arn }]) => arn);

beforeEach(() => {
  finish = {};
  aws.Usage.mockReset();
  aws.Usage.mockImplementation((_: string, { arn }: Function) =>
    Object.assign(new Promise((resolve) => (finish[arn] = (memory) => resolve({ memory }))), { cancel: vi.fn() }),
  );
});

test("asks for a few at a time, and not for what is out of view", async () => {
  const usages = new Usages("dev");
  for (const arn of "abcde") usages.show(f(arn));
  expect(asked()).toEqual(["a", "b", "c"]);
  usages.hide(f("d"));
  finish.b(300);
  await vi.waitFor(() => expect(asked()).toEqual(["a", "b", "c", "e"]));
  expect([usages.of(f("b"))?.memory, usages.of(f("d"))]).toEqual([300, undefined]);
  usages.show(f("b")); // known already
  expect(aws.Usage).toHaveBeenCalledTimes(4);
});

test("reads only what is in view again", async () => {
  const usages = new Usages("dev");
  usages.show(f("a"));
  usages.show(f("b"));
  finish.a(1);
  finish.b(2);
  await vi.waitFor(() => expect(usages.of(f("b"))).toBeDefined());
  usages.hide(f("a"));
  usages.refresh();
  expect(usages.of(f("a"))).toBeUndefined();
  expect([usages.of(f("b"))?.memory, asked()]).toEqual([2, ["a", "b", "b"]]);
});

test("keeps the reason of an error", async () => {
  aws.Usage.mockImplementation(() => Object.assign(Promise.reject(new Error("denied")), { cancel: vi.fn() }));
  const usages = new Usages("dev");
  usages.show(f("a"));
  await vi.waitFor(() => expect(usages.of(f("a"))?.triggersError).toBe("denied"));
});
