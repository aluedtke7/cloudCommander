import { beforeEach, expect, test, vi } from "vitest";
import type { ExecutionStatus } from "../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types";
import { executionsIn } from "./failures";

const mock = vi.hoisted(() => ({ Executions: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions", () => ({ Service: mock }));

const page = (count: number, next = "") => Promise.resolve({ executions: Array.from({ length: count }, (_, i) => ({ arn: String(i) })), next });
const read = () => executionsIn("dev", "orders", "FAILED" as ExecutionStatus, "since", "until");

beforeEach(() => void mock.Executions.mockReset());

test("goes on until the list gets to the period, and to its end", async () => {
  mock.Executions.mockReturnValueOnce(page(0, "a")).mockReturnValueOnce(page(2, "b")).mockReturnValueOnce(page(3));
  expect(await read()).toHaveLength(5);
  expect(mock.Executions.mock.calls.map((call) => call[5])).toEqual(["", "a", "b"]);
});

test("does not read more than a tile shows", async () => {
  mock.Executions.mockReturnValue(page(100, "more"));
  expect(await read()).toHaveLength(100);
  expect(mock.Executions).toHaveBeenCalledTimes(1);
});
