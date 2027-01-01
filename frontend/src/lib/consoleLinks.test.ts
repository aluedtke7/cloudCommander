import { expect, test } from "vitest";
import { consoleUrl, type ConsolePlace } from "./consoleLinks";

const region = "eu-central-1";
const arn = (service: string, rest: string) => `arn:aws:${service}:${region}:111122223333:${rest}`;
const page = (place: object) => consoleUrl(region, { stageId: "dev", ...place } as ConsolePlace)?.replace(`https://${region}.console.aws.amazon.com`, "");

test("knows the page of every resource", () => {
  const cluster = arn("ecs", "cluster/shop");
  for (const [place, want] of [
    [{ view: "executions", stateMachine: arn("states", "stateMachine:orders") }, `/states/home?region=${region}#/statemachines/view/${arn("states", "stateMachine:orders")}`],
    [{ view: "execution", execution: arn("states", "execution:orders:1") }, `/states/home?region=${region}#/v2/executions/details/${arn("states", "execution:orders:1")}`],
    [{ view: "cluster", cluster }, `/ecs/v2/clusters/shop/services?region=${region}`],
    [{ view: "service", cluster, service: arn("ecs", "service/shop/api") }, `/ecs/v2/clusters/shop/services/api/health?region=${region}`],
    [{ view: "task", cluster, task: arn("ecs", "task/shop/0a1b") }, `/ecs/v2/clusters/shop/tasks/0a1b/configuration?region=${region}`],
    [{ view: "taskDefinition", family: "api" }, `/ecs/v2/task-definitions/api?region=${region}`],
    [{ view: "function", function: arn("lambda", "function:check") }, `/lambda/home?region=${region}#/functions/check`],
    [{ view: "repository", repository: arn("ecr", "repository/shop/api") }, `/ecr/repositories/private/111122223333/shop/api?region=${region}`],
    [{ view: "instance", instance: "i-0a1b", name: "web" }, `/ec2/home?region=${region}#InstanceDetails:instanceId=i-0a1b`],
    [{ view: "queue", queue: "https://sqs.x/111122223333/jobs" }, `/sqs/v3/home?region=${region}#/queues/https%3A%2F%2Fsqs.x%2F111122223333%2Fjobs`],
    [{ view: "topic", topic: arn("sns", "orders") }, `/sns/v3/home?region=${region}#/topic/${arn("sns", "orders")}`],
    [{ view: "cache", cache: arn("elasticache", "replicationgroup:cart") }, `/elasticache/home?region=${region}#/redis/cart`],
    [{ view: "cache", cache: arn("elasticache", "serverlesscache:cart") }, `/elasticache/home?region=${region}#/`],
    [{ view: "database", database: arn("rds", "cluster:orders") }, `/rds/home?region=${region}#database:id=orders;is-cluster=true`],
    [{ view: "database", database: arn("rds", "db:orders-1") }, `/rds/home?region=${region}#database:id=orders-1;is-cluster=false`],
    [{ view: "table", table: "shop.orders" }, `/dynamodbv2/home?region=${region}#table?name=shop.orders`],
    [{ view: "api", api: "a1b2", kind: "REST", name: "shop" }, `/apigateway/main/apis/a1b2/resources?api=a1b2&region=${region}`],
    [{ view: "api", api: "a1b2", kind: "HTTP", name: "shop" }, `/apigateway/main/api-detail?api=a1b2&region=${region}`],
    [{ view: "parameter", parameter: "/orders/db" }, `/systems-manager/parameters/%252Forders%252Fdb/description?region=${region}`],
    [{ view: "secret", secret: arn("secretsmanager", "secret:orders/db-AbC123") }, `/secretsmanager/secret?name=orders%2Fdb&region=${region}`],
    [{ view: "dashboard", dashboard: "a b" }, `/cloudwatch/home?region=${region}#dashboards/dashboard/a%20b`],
    [{ view: "logGroup", group: "/ecs/shop" }, `/cloudwatch/home?region=${region}#logsV2:log-groups/log-group/$252Fecs$252Fshop`],
    [{ view: "queues" }, undefined],
    [{ view: "repository", repository: "broken" }, undefined],
  ] as const) {
    expect(page(place)).toBe(want);
  }
});

test("knows the console of every partition", () => {
  const place = { stageId: "dev", view: "taskDefinition", family: "a" } as const;
  expect(consoleUrl("cn-north-1", place)).toContain("https://console.amazonaws.cn/");
  expect(consoleUrl("us-gov-west-1", place)).toContain("https://console.amazonaws-us-gov.com/");
});
