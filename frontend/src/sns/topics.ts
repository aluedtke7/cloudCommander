import { Kind, type Filter, type Numbers, type Subscription, type SubscriptionDetails, type Topic } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sns";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { routeOfArn } from "../lib/arns";
import { totalOf } from "../lib/history";
import type { Route } from "../lib/navigation.svelte";
import { inline, isObject, readJson, type Json } from "../stepfunctions/json";

/** How many subscriptions a topic has, or undefined if AWS does not tell. */
export function countOf({ subscriptions, others }: Topic): number | undefined {
  return subscriptions?.length || (others ?? undefined);
}

/** Whether all subscriptions of a topic are in other accounts. That is only certain if those of this account could be listed. */
export const isForeignOnly = ({ others }: Topic, listError: string): boolean => !listError && !!others;

export const pendingOf = ({ subscriptions }: Topic): number => (subscriptions ?? []).filter((s) => s.pending).length;

export function isOfKind(topic: Topic, kind: Kind, numbers: Numbers | undefined): boolean {
  switch (kind) {
    case Kind.KindFailed:
      return totalOf(numbers?.failed) > 0;
    case Kind.KindPending:
      return pendingOf(topic) > 0;
    case Kind.KindUnsubscribed:
      return countOf(topic) === 0;
    default:
      return topic.fifo;
  }
}

/** Whether a topic is one of those the user wants to see. */
export function matches(topic: Topic, { kinds, search }: Filter, numbers: Numbers | undefined): boolean {
  if (kinds?.length && !kinds.some((kind) => isOfKind(topic, kind, numbers))) return false;
  const query = search.trim().toLowerCase();
  return [topic.name, ...(topic.subscriptions ?? []).map((s) => s.name)].some((text) => text.toLowerCase().includes(query));
}

const isEmail = ({ protocol }: Subscription) => protocol.startsWith("email");

/** Who receives the messages of a topic. The addresses of people are only counted. */
export function targetsOf({ subscriptions }: Topic): { named: Subscription[]; emails: number } {
  const all = subscriptions ?? [];
  return { named: all.filter((s) => !isEmail(s)), emails: all.filter(isEmail).length };
}

/** Returns the view of a target, if it is in this stage and the app can show it. */
export function routeOfTarget({ protocol, endpoint }: Subscription, stage: Pick<Stage, "id" | "accountId" | "region">): Route | undefined {
  return protocol === "sqs" || protocol === "lambda" ? routeOfArn(endpoint, stage) : undefined;
}

/** Whether an ARN is that of a topic in this stage. */
export const isTopicOf = (arn: string, { accountId, region }: Pick<Stage, "accountId" | "region">): boolean =>
  arn.startsWith(`arn:aws:sns:${region}:${accountId}:`) && arn.split(":").length === 6;

/** Those whose dead-letter queue has messages. SNS counts failures only per topic, so this is the best hint. */
export const suspectsIn = (subscriptions: SubscriptionDetails[]): SubscriptionDetails[] => subscriptions.filter((s) => !!s.deadLetter?.messages);

/** Writes a filter policy in short, such as "type: created, shipped". What has no short form stays JSON. */
export function filterText(policy: string): string {
  const content = readJson(policy);
  if (!isObject(content)) return policy;
  return Object.entries(content)
    .map(([key, rule]) => (Array.isArray(rule) && key !== "$or" ? conditionsText(key, rule) : `${key}: ${inline(rule)}`))
    .join("; ");
}

function conditionsText(key: string, conditions: Json[]): string {
  const [first] = conditions;
  // A comparison reads best without the colon.
  if (conditions.length === 1 && isObject(first) && Array.isArray(first.numeric)) return `${key} ${comparisonsText(first.numeric)}`;
  return `${key}: ${conditions.map((c) => (typeof c === "string" ? c : isObject(c) && Array.isArray(c.numeric) ? comparisonsText(c.numeric) : inline(c))).join(", ")}`;
}

/** Writes [">", 0, "<=", 150] as "> 0, <= 150". */
function comparisonsText(parts: Json[]): string {
  const text = (part: Json) => (typeof part === "string" ? part : inline(part));
  return parts.map((part, i) => text(part) + (i === parts.length - 1 ? "" : i % 2 ? ", " : " ")).join("");
}
