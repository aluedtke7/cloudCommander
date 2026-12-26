import { expect, test, vi } from "vitest";
import { Settling } from "./settling";

vi.mock("../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types", () => ({ ExecutionStatus: { ExecutionStatusRunning: "RUNNING" } }));

const [running, failed] = ["RUNNING", "FAILED"] as unknown as Parameters<Settling["pause"]>[0][];

test("reads again for a while after a change", () => {
  let now = 0;
  const settling = new Settling(() => now);
  expect([settling.pause(failed, false), settling.pause(running, false)]).toEqual([undefined, 10_000]);
  now = 60_000;
  settling.begin();
  expect([settling.pause(failed, true), settling.pause(running, true)]).toEqual([2_000, 2_000]);
  now += 15_000;
  expect([settling.pause(failed, true), settling.pause(running, true)]).toEqual([undefined, 10_000]);
});

test("waits for a new execution, but not for ever", () => {
  let now = 0;
  const settling = new Settling(() => now);
  const missing = "operation error SFN: DescribeExecution, ExecutionDoesNotExist: Execution Does Not Exist";
  expect(settling.pauseAfter(missing)).toBe(2_000);
  expect(settling.pauseAfter("AccessDeniedException")).toBeUndefined();
  now = 15_000;
  expect(settling.pauseAfter(missing)).toBeUndefined();
});
