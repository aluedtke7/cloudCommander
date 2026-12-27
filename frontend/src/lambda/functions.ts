import type { Answer, Call, Details, Filter, Function, Numbers, Trigger } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import type { Caller } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { nameOf } from "../lib/format";
import { Trait } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";

const languages: [RegExp, string][] = [
  [/^nodejs(\d+)\.x$/, "Node.js"],
  [/^python(.+)$/, "Python"],
  [/^java(\d+)/, "Java"],
  [/^dotnet(\d+)$/, ".NET"],
  [/^ruby(.+)$/, "Ruby"],
];

/** Writes a runtime like "Python 3.13". Those that are not known keep the name AWS uses. */
export function runtimeName({ runtime, container }: Pick<Function, "runtime" | "container">): string {
  if (container) return "Container";
  if (runtime === "provided.al2023") return "Amazon Linux 2023";
  if (runtime === "provided.al2") return "Amazon Linux 2";
  for (const [pattern, language] of languages) {
    const version = pattern.exec(runtime)?.[1];
    if (version) return `${language} ${version}`;
  }
  return runtime;
}

const services: Record<string, string> = {
  apigateway: "API Gateway",
  cloudfront: "CloudFront",
  dynamodb: "DynamoDB",
  elasticloadbalancing: "Load Balancer",
  events: "EventBridge",
  kafka: "Kafka",
  kinesis: "Kinesis",
  logs: "CloudWatch Logs",
  s3: "S3",
  sns: "SNS",
  sqs: "SQS",
  transfer: "Transfer Family",
};

export function triggerText({ service, name }: Trigger): string {
  const known = services[service] ?? service;
  return name ? `${known}: ${name}` : known;
}

/** Writes how many invocations have failed, such as "0,5 %". A few among many must not look like none. */
export function share(part: number, total: number, language: string): string {
  const percent = total ? (100 * part) / total : 0;
  const text = (n: number) => `${n.toLocaleString(language, { maximumFractionDigits: 1 })} %`;
  return percent > 0 && percent < 0.1 ? `< ${text(0.1)}` : text(percent);
}

/** Whether the filter depends on numbers of CloudWatch. */
export function needsNumbers({ traits }: Pick<Filter, "traits">): boolean {
  return !!traits?.some((trait) => trait !== Trait.TraitOutdated);
}

export function hasTrait(f: Function, trait: Trait, numbers: Numbers | undefined): boolean {
  switch (trait) {
    case Trait.TraitErrors:
      return !!numbers?.errors;
    case Trait.TraitThrottled:
      return !!numbers?.throttled;
    default:
      return f.outdated;
  }
}

/** Whether a function passes the filter. The search also finds what is known to invoke it. */
export function matches(f: Function, filter: Filter, numbers: Numbers | undefined, sources: string[]): boolean {
  if (filter.traits?.length && !filter.traits.some((trait) => hasTrait(f, trait, numbers))) return false;
  if (filter.runtime && filter.runtime !== runtimeName(f)) return false;
  const query = filter.search.trim().toLowerCase();
  return !query || [f.name, ...sources].some((s) => s.toLowerCase().includes(query));
}

/** The state of a function in one word, as a key of StatusLabel. */
export function functionState({ state, update }: Pick<Details, "state" | "update">): string {
  if (state === "Failed") return "functionFailed";
  if (state === "Pending") return "creating";
  if (update === "InProgress") return "updating";
  if (update === "Failed") return "updateFailed";
  return state === "Inactive" ? "inactive" : "active";
}

/** The ARNs of the state machines that invoke a function, by name or by ARN. */
export function callersOf({ arn, name }: Pick<Function, "arn" | "name">, callers: Caller[]): string[] {
  return [...new Set(callers.filter((c) => c.function === arn || c.function === name).map((c) => c.stateMachine))];
}

export const callerText = (stateMachine: string) => `Step Functions: ${nameOf(stateMachine)}`;

/** The clock of the computer may differ from that of AWS. More, and AWS would refuse every request. */
const clockTolerance = 5 * 60_000;

/** Describes an invocation by the user, to look for its log. Its ID is certain, so the time may be rough. */
export function callOfAnswer(name: string, answer: Answer): Call {
  const shifted = (time: string, by: number) => new Date(new Date(time).getTime() + by).toISOString();
  return {
    function: name,
    requestId: answer.requestId,
    started: shifted(answer.started, -clockTolerance),
    stopped: shifted(answer.stopped, clockTolerance),
    failed: answer.failed,
  };
}
