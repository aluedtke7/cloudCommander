import { expect, test, vi } from "vitest";
import type { Invocation } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { InvocationLines } from "./invocationLog.svelte";

const aws = vi.hoisted(() => ({ InvocationLog: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda", () => ({ Service: aws }));

test("marks what says why an invocation has failed", async () => {
  const messages = [
    "START RequestId: r",
    '2026/12/27 14:00:01 {"errorMessage":"no such user","errorType":"errorString"}',
    "2026-12-27T14:00:01.000Z r Task timed out after 3.00 seconds",
    'got {"errorMessage":"not found"} from the API',
  ];
  const lines = messages.map((message) => ({ time: "2026-12-27T14:00:01Z", message }));
  aws.InvocationLog.mockReturnValue(Object.assign(Promise.resolve({ lines, trimmed: false }), { cancel: vi.fn() }));
  const log = new InvocationLines("dev", "group", {} as Invocation);
  await log.start();
  expect(log.lines.map((l) => l.level)).toEqual([undefined, "error", "error", undefined]);
});
