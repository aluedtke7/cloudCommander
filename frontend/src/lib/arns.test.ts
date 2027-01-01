import { expect, test, vi } from "vitest";
import { routeOfArn } from "./arns";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs", () => ({ Kind: {}, MoveStatus: {} }));

test("leads to resources in the same stage", () => {
  const stage = { id: "dev", accountId: "111122223333", region: "eu-central-1" };
  const arn = (service: string, rest: string, account = "111122223333", region = "eu-central-1") => `arn:aws:${service}:${region}:${account}:${rest}`;
  const check = arn("lambda", "function:check");
  const orders = arn("states", "stateMachine:orders");
  expect(routeOfArn(check, stage)).toEqual({ stageId: "dev", view: "function", function: check });
  expect(routeOfArn(`${check}:live`, stage)).toEqual({ stageId: "dev", view: "function", function: check });
  expect(routeOfArn(`${orders}:live`, stage)).toEqual({ stageId: "dev", view: "executions", stateMachine: orders });
  expect(routeOfArn(arn("sqs", "jobs"), stage)).toMatchObject({ view: "queue" });
  for (const other of [arn("lambda", "function:check", "444455556666"), arn("states", "stateMachine:x", "111122223333", "us-east-1"), arn("sqs", "jobs", "444455556666"), arn("s3", "x"), "https://example.com", ""]) {
    expect(routeOfArn(other, stage)).toBeUndefined();
  }
});
