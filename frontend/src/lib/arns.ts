import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { queueUrl } from "../sqs/queues";
import type { Route } from "./navigation.svelte";

/** Returns the view of what an ARN names, if it is in this stage and the app can show it. */
export function routeOfArn(arn: string, stage: Pick<Stage, "id" | "accountId" | "region">): Route | undefined {
  const url = queueUrl(arn, stage);
  if (url) return { stageId: stage.id, view: "queue", queue: url };
  const [, , service, region, account, type] = arn.split(":");
  if (region !== stage.region || account !== stage.accountId) return undefined;
  // The view is about the function or the state machine, not about one of its versions or aliases.
  const whole = arn.split(":").slice(0, 7).join(":");
  if (service === "lambda" && type === "function") return { stageId: stage.id, view: "function", function: whole };
  if (service === "states" && type === "stateMachine") return { stageId: stage.id, view: "executions", stateMachine: whole };
  return undefined;
}
