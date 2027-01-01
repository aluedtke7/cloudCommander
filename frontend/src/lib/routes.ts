import { Kind, type Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
import { executionName, nameOf, path, repositoryName, secretName } from "./format";
import type { IconName } from "./Icon.svelte";
import type { Route } from "./navigation.svelte";
import { ownNames } from "./ownNames.svelte";

/** The services with views of their own, in the order in which the search shows them. */
export const awsServices = ["stepfunctions", "ecs", "lambda", "ecr", "ec2", "dynamodb", "rds", "elasticache", "apigateway", "sns", "sqs", "parameters", "secrets", "dashboards", "logs"] as const;
export type AwsService = (typeof awsServices)[number];

/** The AWS service a view belongs to. The logs of tasks are reached from others. */
export function serviceOf(view: Route["view"] | undefined): AwsService | undefined {
  switch (view) {
    case "stateMachines":
    case "executions":
    case "execution":
      return "stepfunctions";
    case "clusters":
    case "cluster":
    case "service":
    case "revisions":
    case "taskDefinitions":
    case "taskDefinition":
    case "definitionRevisions":
      return "ecs";
    case "functions":
    case "function":
      return "lambda";
    case "repositories":
    case "repository":
      return "ecr";
    case "instances":
    case "instance":
      return "ec2";
    case "topics":
    case "topic":
      return "sns";
    case "tables":
    case "table":
    case "items":
      return "dynamodb";
    case "databases":
    case "database":
      return "rds";
    case "caches":
    case "cache":
      return "elasticache";
    case "apis":
    case "api":
    case "apiRequests":
      return "apigateway";
    case "queues":
    case "queue":
      return "sqs";
    case "parameters":
    case "parameter":
    case "parameterComparison":
      return "parameters";
    case "secrets":
    case "secret":
      return "secrets";
    case "dashboards":
    case "dashboard":
      return "dashboards";
    case "logGroups":
    case "logGroup":
      return "logs";
  }
  return undefined;
}

/** Names what a view shows, or returns nothing for the overview of a stage. */
export function titleOf(route: Route): string {
  switch (route.view) {
    case "stage":
      return "";
    case "stateMachines":
      return "Step Functions";
    case "clusters":
      return "ECS";
    case "taskDefinitions":
      return "Task Definitions";
    case "functions":
      return "Lambda";
    case "repositories":
      return "ECR";
    case "instances":
      return "EC2";
    case "queues":
      return "SQS";
    case "parameters":
      return "Parameter Store";
    case "topics":
      return "SNS";
    case "tables":
      return "DynamoDB";
    case "databases":
      return "RDS";
    case "caches":
      return "ElastiCache";
    case "apis":
      return "API Gateway";
    case "secrets":
      return "Secrets Manager";
    case "dashboards":
      return "Dashboards";
    case "logGroups":
      return "CloudWatch Logs";
    case "executions":
      return nameOf(route.stateMachine);
    case "execution":
      return executionName(route.execution);
    case "cluster":
      return nameOf(route.cluster);
    case "service":
    case "revisions":
      return nameOf(route.service);
    case "taskDefinition":
    case "definitionRevisions":
      return route.family;
    case "function":
      return nameOf(route.function);
    case "repository":
      return repositoryName(route.repository);
    case "instance":
    case "api":
    case "apiRequests":
      return route.name;
    case "queue":
      return nameOf(route.queue);
    case "topic":
      return nameOf(route.topic);
    case "table":
    case "items":
      return route.table;
    case "database":
      return nameOf(route.database);
    case "cache":
      return nameOf(route.cache);
    case "parameter":
      return route.parameter;
    case "secret":
      return secretName(route.secret);
    case "parameterComparison":
      return route.folder;
    case "dashboard":
      return route.dashboard;
    case "ownDashboard":
      return ownNames.all[route.dashboard]?.name ?? "Dashboard";
    case "logs":
      return path(route.target.path);
    case "logGroup":
      return route.group;
  }
}

export function iconOf(route: Route): IconName {
  if (route.view === "logs") return "lines";
  if (route.view === "ownDashboard") return "dashboard";
  if (route.view === "taskDefinitions" || route.view === "taskDefinition" || route.view === "definitionRevisions") return "document";
  const icons = { stepfunctions: "flow", ecs: "box", lambda: "lambda", ecr: "layers", ec2: "server", dynamodb: "table", rds: "database", elasticache: "memory", apigateway: "api", sns: "topic", sqs: "queue", parameters: "parameter", secrets: "secret", dashboards: "dashboard", logs: "lines" } as const;
  const service = serviceOf(route.view);
  return service ? icons[service] : "key";
}

/** Returns the view of a resource. */
export function routeTo(stageId: string, { kind, id, name, parent }: Resource): Route {
  switch (kind) {
    case Kind.Cluster:
      return { stageId, view: "cluster", cluster: id };
    case Kind.ECSService:
      return { stageId, view: "service", cluster: parent, service: id };
    case Kind.TaskDefinition:
      return { stageId, view: "taskDefinition", family: id };
    case Kind.Function:
      return { stageId, view: "function", function: id };
    case Kind.Repository:
      return { stageId, view: "repository", repository: id };
    case Kind.Instance:
      return { stageId, view: "instance", instance: id, name };
    case Kind.Queue:
      return { stageId, view: "queue", queue: id };
    case Kind.Parameter:
      return { stageId, view: "parameter", parameter: id };
    case Kind.Topic:
      return { stageId, view: "topic", topic: id };
    case Kind.Table:
      return { stageId, view: "table", table: id };
    case Kind.Cache:
      return { stageId, view: "cache", cache: id };
    case Kind.Database:
      return { stageId, view: "database", database: id };
    case Kind.API:
      return { stageId, view: "api", api: id, kind: parent, name };
    case Kind.Secret:
      return { stageId, view: "secret", secret: id };
    case Kind.Dashboard:
      return { stageId, view: "dashboard", dashboard: id };
    case Kind.LogGroup:
      return { stageId, view: "logGroup", group: id };
    default:
      return { stageId, view: "executions", stateMachine: id };
  }
}

/** Returns the resource whose view it is, if it is one. */
export function resourceOf(route: Route | undefined): Resource | undefined {
  switch (route?.view) {
    case "executions":
      return { kind: Kind.StateMachine, id: route.stateMachine, name: nameOf(route.stateMachine), parent: "" };
    case "cluster":
      return { kind: Kind.Cluster, id: route.cluster, name: nameOf(route.cluster), parent: "" };
    case "service":
      return { kind: Kind.ECSService, id: route.service, name: nameOf(route.service), parent: route.cluster };
    case "taskDefinition":
      return { kind: Kind.TaskDefinition, id: route.family, name: route.family, parent: "" };
    case "function":
      return { kind: Kind.Function, id: route.function, name: nameOf(route.function), parent: "" };
    case "repository":
      return { kind: Kind.Repository, id: route.repository, name: repositoryName(route.repository), parent: "" };
    case "instance":
      return { kind: Kind.Instance, id: route.instance, name: route.name, parent: "" };
    case "queue":
      return { kind: Kind.Queue, id: route.queue, name: nameOf(route.queue), parent: "" };
    case "parameter":
      return { kind: Kind.Parameter, id: route.parameter, name: route.parameter, parent: "" };
    case "topic":
      return { kind: Kind.Topic, id: route.topic, name: nameOf(route.topic), parent: "" };
    case "table":
      return { kind: Kind.Table, id: route.table, name: route.table, parent: "" };
    case "cache":
      return { kind: Kind.Cache, id: route.cache, name: nameOf(route.cache), parent: "" };
    case "database":
      return { kind: Kind.Database, id: route.database, name: nameOf(route.database), parent: isCluster(route.database) ? "cluster" : "" };
    case "api":
      return { kind: Kind.API, id: route.api, name: route.name, parent: route.kind };
    case "secret":
      return { kind: Kind.Secret, id: route.secret, name: secretName(route.secret), parent: "" };
    case "dashboard":
      return { kind: Kind.Dashboard, id: route.dashboard, name: route.dashboard, parent: "" };
    case "logGroup":
      return { kind: Kind.LogGroup, id: route.group, name: route.group, parent: "" };
  }
  return undefined;
}

/** Whether two routes are about the same resource. Those of different kinds may have the same ID, as some are only names. */
export function sameResource(a: Route | undefined, b: Route | undefined): boolean {
  const [one, other] = [resourceOf(a), resourceOf(b)];
  return !!one && !!other && a!.stageId === b!.stageId && one.kind === other.kind && one.id === other.id;
}

/** Whether an ARN of RDS is that of a cluster. */
const isCluster = (arn: string) => arn.split(":")[5] === "cluster";

/** What a route needs besides its stage, to tell whether a saved one is usable. */
const fields: Record<Route["view"], string[]> = {
  stage: [],
  stateMachines: [],
  clusters: [],
  taskDefinitions: [],
  functions: [],
  repositories: [],
  instances: [],
  queues: [],
  parameters: [],
  secrets: [],
  topics: [],
  apis: [],
  tables: [],
  databases: [],
  caches: [],
  dashboards: [],
  logGroups: [],
  executions: ["stateMachine"],
  execution: ["execution"],
  cluster: ["cluster"],
  service: ["cluster", "service"],
  revisions: ["cluster", "service", "deployed"],
  taskDefinition: ["family"],
  definitionRevisions: ["family", "revision"],
  function: ["function"],
  repository: ["repository"],
  instance: ["instance", "name"],
  queue: ["queue"],
  parameter: ["parameter"],
  secret: ["secret"],
  topic: ["topic"],
  table: ["table"],
  items: ["table"],
  database: ["database"],
  cache: ["cache"],
  api: ["api", "kind", "name"],
  apiRequests: ["api", "kind", "name", "apiStage"],
  parameterComparison: ["folder", "other"],
  dashboard: ["dashboard"],
  ownDashboard: ["dashboard"],
  logs: ["target"],
  logGroup: ["group"],
};

/** Whether two routes lead to the same entry. Names may change, and details such as the stream of a log group or the stage of an API do not count. */
export function sameEntry(a: Route, b: Route): boolean {
  const [one, other] = [a, b] as (Route & Record<string, unknown>)[];
  return a.stageId === b.stageId && a.view === b.view && fields[a.view].every((field) => field === "name" || one[field] === other[field]);
}

/** Another version of the app may have saved something else. */
export function isRoute(value: unknown): value is Route {
  const route = value as Route & Record<string, unknown>;
  if (typeof route?.stageId !== "string" || !Object.hasOwn(fields, route.view)) return false;
  if (route.view === "logs" && !(Array.isArray(route.target?.tasks) && Array.isArray(route.target.path))) return false;
  if (route.view === "revisions" && !Array.isArray(route.deployed)) return false;
  return fields[route.view].every((name) => !!route[name]);
}
