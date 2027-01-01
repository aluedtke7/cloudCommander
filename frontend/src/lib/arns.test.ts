import { expect, test, vi } from "vitest";
import { routeOfAddress, routeOfArn } from "./arns";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs", () => ({ Kind: {}, MoveStatus: {} }));

test("leads to resources in the same stage", () => {
  const stage = { id: "dev", accountId: "111122223333", region: "eu-central-1" };
  const arn = (service: string, rest: string, account = "111122223333", region = "eu-central-1") => `arn:aws:${service}:${region}:${account}:${rest}`;
  const check = arn("lambda", "function:check");
  const orders = arn("states", "stateMachine:orders");
  expect(routeOfArn(check, stage)).toEqual({ stageId: "dev", view: "function", function: check });
  expect(routeOfArn(`${check}:live`, stage)).toEqual({ stageId: "dev", view: "function", function: check });
  expect(routeOfArn(`${orders}:live`, stage)).toEqual({ stageId: "dev", view: "executions", stateMachine: orders });
  expect([arn("dynamodb", "table/orders"), arn("dynamodb", "table/orders/stream/2026-12-31T12:00:00.000")].map((a) => routeOfArn(a, stage))).toEqual(Array(2).fill({ stageId: "dev", view: "table", table: "orders" }));
  expect(routeOfArn(arn("sqs", "jobs"), stage)).toMatchObject({ view: "queue" });
  for (const other of [arn("lambda", "function:check", "444455556666"), arn("states", "stateMachine:x", "111122223333", "us-east-1"), arn("sqs", "jobs", "444455556666"), arn("s3", "x"), arn("ssm", "parameter/plain"), arn("ecs", "service/api"), arn("rds", "snapshot:orders"), arn("elasticache", "snapshot:cart"), arn("sns", "endpoint/GCM/shop/0a1b"), arn("ecs", "task/shop/0a1b"), arn("states", "express:orders:1:2"), "https://example.com", ""]) {
    expect(routeOfArn(other, stage)).toBeUndefined();
  }
});

test("leads to what a value in an item names", () => {
  const stage = { id: "dev", accountId: "111122223333", region: "eu-central-1" };
  const arn = (service: string, rest: string) => `arn:aws:${service}:eu-central-1:111122223333:${rest}`;
  const url = "https://sqs.eu-central-1.amazonaws.com/111122223333/";
  for (const [text, want] of [
    [arn("states", "execution:orders:4711"), { view: "execution", execution: arn("states", "execution:orders:4711") }],
    [arn("sns", "events:0a1b"), { view: "topic", topic: arn("sns", "events") }],
    [arn("secretsmanager", "secret:shop/db-AbCdEf"), { view: "secret", secret: arn("secretsmanager", "secret:shop/db-AbCdEf") }],
    [arn("logs", "log-group:/aws/lambda/check:*"), { view: "logGroup", group: "/aws/lambda/check" }],
    [arn("ssm", "parameter/shop/url"), { view: "parameter", parameter: "/shop/url" }],
    [arn("rds", "cluster:orders"), { view: "database", database: arn("rds", "cluster:orders") }],
    [arn("elasticache", "replicationgroup:cart"), { view: "cache", cache: arn("elasticache", "replicationgroup:cart") }],
    [arn("ecs", "cluster/shop"), { view: "cluster", cluster: arn("ecs", "cluster/shop") }],
    [arn("ecs", "service/shop/api"), { view: "service", cluster: arn("ecs", "cluster/shop"), service: arn("ecs", "service/shop/api") }],
    [`${url}jobs.fifo`, { view: "queue", queue: `${url}jobs.fifo` }],
  ] as const) {
    expect(routeOfAddress(text, stage)).toEqual({ stageId: "dev", ...want });
  }
  for (const text of ["orders", url, `${url}a/b`, url.replace("1111", "4444") + "jobs", "https://example.com/jobs"]) expect(routeOfAddress(text, stage)).toBeUndefined();
});
