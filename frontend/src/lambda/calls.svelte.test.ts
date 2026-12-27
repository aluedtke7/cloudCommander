import { beforeEach, expect, test, vi } from "vitest";
import { callOf, FunctionCall } from "./calls.svelte";

const aws = vi.hoisted(() => ({ Invoke: vi.fn(), Answer: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda", () => ({ Service: aws }));

const answer = { requestId: "id-1", payload: "null", failed: false };

beforeEach(() => {
  vi.resetAllMocks();
  aws.Invoke.mockResolvedValue("call-1");
});

test("asks for the answer until the function has ended", async () => {
  aws.Answer.mockResolvedValueOnce(null).mockResolvedValueOnce(null).mockResolvedValueOnce(answer);
  const call = new FunctionCall("dev", "orders");
  await call.start('{"a":1}', "orders");
  expect(aws.Invoke).toHaveBeenCalledExactlyOnceWith("dev", "orders", '{"a":1}', "orders");
  expect([call.running, call.event]).toEqual([true, '{"a":1}']);
  await vi.waitFor(() => expect(call.running).toBe(false));
  expect(call.answer).toEqual(answer);
  expect(aws.Answer.mock.calls).toEqual([["call-1"], ["call-1"], ["call-1"]]);
});

test("keeps what is shown if the invocation is not allowed", async () => {
  aws.Answer.mockResolvedValue(answer);
  const call = new FunctionCall("dev", "orders");
  await call.start("{}", "orders");
  await vi.waitFor(() => expect(call.answer).toEqual(answer));
  aws.Invoke.mockRejectedValue(new Error("not allowed"));
  await expect(call.start("[]", "order")).rejects.toThrow("not allowed");
  expect([call.answer, call.running, call.event]).toEqual([answer, false, "{}"]);
});

test("tells an error of AWS, never invokes again by itself, and forgets it", async () => {
  aws.Answer.mockRejectedValue(new Error("denied"));
  const call = new FunctionCall("dev", "orders");
  await call.start("{}", "orders");
  await vi.waitFor(() => expect(call.error).toBe("denied"));
  expect(call.running).toBe(false);
  expect(aws.Invoke).toHaveBeenCalledTimes(1);
  call.close();
  expect([call.started, call.error]).toEqual([undefined, ""]);
});

test("remembers the call of a function per stage", () => {
  expect(callOf("dev", "orders")).toBe(callOf("dev", "orders"));
  expect(callOf("dev", "orders")).not.toBe(callOf("prod", "orders"));
});
