import { nameOf, secretName } from "./format";
import type { Route } from "./navigation.svelte";

/** Something that has a page in the AWS console. A task has no view of its own, so there is no route to it. */
export type ConsolePlace = Route | { view: "task"; cluster: string; task: string };

/** Returns the address of a page in the AWS console, or nothing if there is none for this place. */
export function consoleUrl(region: string, place: ConsolePlace): string | undefined {
  const page = pageOf(region, place);
  return page && consoleHome(region) + page;
}

function consoleHome(region: string): string {
  if (region.startsWith("cn-")) return "https://console.amazonaws.cn";
  if (region.startsWith("us-gov-")) return "https://console.amazonaws-us-gov.com";
  return `https://${region}.console.aws.amazon.com`;
}

function pageOf(region: string, place: ConsolePlace): string | undefined {
  const inRegion = `region=${region}`;
  const encoded = encodeURIComponent;
  switch (place.view) {
    case "executions":
      return `/states/home?${inRegion}#/statemachines/view/${place.stateMachine}`;
    case "execution":
      return `/states/home?${inRegion}#/v2/executions/details/${place.execution}`;
    case "cluster":
      return `/ecs/v2/clusters/${nameOf(place.cluster)}/services?${inRegion}`;
    case "service":
      return `/ecs/v2/clusters/${nameOf(place.cluster)}/services/${nameOf(place.service)}/health?${inRegion}`;
    case "task":
      return `/ecs/v2/clusters/${nameOf(place.cluster)}/tasks/${nameOf(place.task)}/configuration?${inRegion}`;
    case "taskDefinition":
      return `/ecs/v2/task-definitions/${place.family}?${inRegion}`;
    case "function":
      return `/lambda/home?${inRegion}#/functions/${nameOf(place.function)}`;
    case "repository": {
      // The name may have slashes, which are part of the path here.
      const [, account, name] = /^arn:[^:]*:ecr:[^:]*:(\d+):repository\/(.+)$/.exec(place.repository) ?? [];
      return name && `/ecr/repositories/private/${account}/${name}?${inRegion}`;
    }
    case "instance":
      return `/ec2/home?${inRegion}#InstanceDetails:instanceId=${place.instance}`;
    case "queue":
      return `/sqs/v3/home?${inRegion}#/queues/${encoded(place.queue)}`;
    case "topic":
      return `/sns/v3/home?${inRegion}#/topic/${place.topic}`;
    case "table":
      return `/dynamodbv2/home?${inRegion}#table?name=${encoded(place.table)}`;
    case "cache":
      // The address of others depends on more than their ARN, so they lead to the overview.
      return `/elasticache/home?${inRegion}#/${place.cache.includes(":replicationgroup:") ? `redis/${nameOf(place.cache)}` : ""}`;
    case "database":
      return `/rds/home?${inRegion}#database:id=${nameOf(place.database)};is-cluster=${place.database.includes(":cluster:")}`;
    case "api": {
      const page = place.kind === "REST" ? `apis/${place.api}/resources` : "api-detail";
      return `/apigateway/main/${page}?api=${place.api}&${inRegion}`;
    }
    case "parameter":
      // The console decodes the name twice.
      return `/systems-manager/parameters/${encoded(encoded(place.parameter))}/description?${inRegion}`;
    case "secret":
      return `/secretsmanager/secret?name=${encoded(secretName(place.secret))}&${inRegion}`;
    case "dashboard":
      return `/cloudwatch/home?${inRegion}#dashboards/dashboard/${encoded(place.dashboard)}`;
    case "logGroup":
      // CloudWatch encodes twice as well, and writes $ in place of %.
      return `/cloudwatch/home?${inRegion}#logsV2:log-groups/log-group/${encoded(encoded(place.group)).replaceAll("%", "$")}`;
    default:
      return undefined;
  }
}
