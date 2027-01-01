import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { queueUrl } from "../sqs/queues";
import type { Route } from "./navigation.svelte";

/** Returns the view of what an ARN names, if it is in this stage and the app can show it. */
export function routeOfArn(arn: string, stage: Pick<Stage, "id" | "accountId" | "region">): Route | undefined {
  const url = queueUrl(arn, stage);
  if (url) return { stageId: stage.id, view: "queue", queue: url };
  const [, , service, region, account, type, name] = arn.split(":");
  if (region !== stage.region || account !== stage.accountId) return undefined;
  // The view is about the function or the state machine, not about one of its versions or aliases.
  const whole = arn.split(":").slice(0, 7).join(":");
  if (service === "lambda" && type === "function") return { stageId: stage.id, view: "function", function: whole };
  if (service === "states" && type === "stateMachine") return { stageId: stage.id, view: "executions", stateMachine: whole };
  if (service === "states" && type === "execution") return { stageId: stage.id, view: "execution", execution: arn };
  // Apps and devices for push messages have a slash in theirs.
  if (service === "sns" && type && !type.includes("/")) return { stageId: stage.id, view: "topic", topic: arn.split(":").slice(0, 6).join(":") };
  if (service === "secretsmanager" && type === "secret" && name) return { stageId: stage.id, view: "secret", secret: whole };
  if (service === "logs" && type === "log-group" && name) return { stageId: stage.id, view: "logGroup", group: name };
  // Without another slash, the ARN does not tell whether the name begins with one.
  if (service === "ssm" && /^parameter\/.+\//.test(type ?? "")) return { stageId: stage.id, view: "parameter", parameter: type.slice("parameter".length) };
  if (service === "rds" && (type === "db" || type === "cluster") && name) return { stageId: stage.id, view: "database", database: arn };
  if (service === "elasticache" && ["replicationgroup", "cluster", "serverlesscache"].includes(type ?? "") && name) return { stageId: stage.id, view: "cache", cache: arn };
  if (service === "ecs") return routeOfContainers(arn, type ?? "", stage.id);
  // Its indexes and streams have longer ARNs, such as table/orders/stream/2026-12-31T12:00:00.000.
  if (service === "dynamodb" && type?.startsWith("table/")) return { stageId: stage.id, view: "table", table: type.split("/")[1] };
  return undefined;
}

function routeOfContainers(arn: string, resource: string, stageId: string): Route | undefined {
  const [kind, cluster, name] = resource.split("/");
  if (kind === "cluster" && cluster) return { stageId, view: "cluster", cluster: arn };
  // The older ARNs of services do not name the cluster.
  if (kind !== "service" || !name) return undefined;
  return { stageId, view: "service", cluster: arn.replace(`:${resource}`, `:cluster/${cluster}`), service: arn };
}

/** Returns the view of what a text names, if the text is an ARN or the URL of a queue. */
export function routeOfAddress(text: string, stage: Pick<Stage, "id" | "accountId" | "region">): Route | undefined {
  if (text.startsWith("arn:")) return routeOfArn(text, stage);
  const prefix = `https://sqs.${stage.region}.amazonaws.com/${stage.accountId}/`;
  return text.startsWith(prefix) && /^[\w-]+(\.fifo)?$/.test(text.slice(prefix.length)) ? { stageId: stage.id, view: "queue", queue: text } : undefined;
}
