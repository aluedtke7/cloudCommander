import type { Consumer } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/consumers";
import { Kind, MoveStatus, type Filter, type Move, type Numbers, type Queue } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { duration, nameOf } from "../lib/format";

/** A queue is behind if a message has been waiting for this many seconds. */
export const backlogAge = 600;

/** How long the oldest message has been waiting, in seconds. CloudWatch is late, so an empty queue may still seem to have one. */
export function ageOf({ ready, inFlight }: Queue, numbers: Numbers | undefined): number | undefined {
  return ready + inFlight > 0 ? (numbers?.age ?? undefined) : undefined;
}

/** Whether messages wait too long. In a dead-letter queue, that is normal. */
export function isBehind(queue: Queue, numbers: Numbers | undefined): boolean {
  return !queue.sources?.length && (ageOf(queue, numbers) ?? 0) >= backlogAge;
}

/** How many messages wait in the dead-letter queue of a queue. Undefined if that is not known. */
export function deadLettersOf({ deadLetter }: Queue, all: Queue[]): number | undefined {
  const other = deadLetter && all.find((q) => q.url === deadLetter.url);
  return other && !other.error ? other.ready : undefined;
}

export function isOfKind(queue: Queue, kind: Kind, numbers: Numbers | undefined, all: Queue[]): boolean {
  switch (kind) {
    case Kind.KindBacklog:
      return isBehind(queue, numbers);
    case Kind.KindDeadLetters:
      return !!deadLettersOf(queue, all);
    case Kind.KindFIFO:
      return queue.fifo;
    default:
      return !queue.error && !queue.deadLetter && !queue.sources?.length;
  }
}

/** Whether a queue is one of those the user wants to see. */
export function matches(queue: Queue, { kinds, search }: Filter, numbers: Numbers | undefined, all: Queue[]): boolean {
  if (kinds?.length && !kinds.some((kind) => isOfKind(queue, kind, numbers, all))) return false;
  const query = search.trim().toLowerCase();
  return [queue.name, ...(queue.consumers ?? []).map((c) => c.name)].some((text) => text.toLowerCase().includes(query));
}

/** Writes a number of seconds without parts that are zero, such as "30 s" or "4 d". */
export function span(seconds: number, language: string): string {
  if (seconds < 10) return `${Math.round(seconds)} s`;
  return duration(seconds * 1000, language).replace(/ 0 (h|min|s)$/, "");
}

/** Whether messages are being moved right now. */
export const isMoving = (move: Move | null | undefined): boolean => move?.status === MoveStatus.MoveRunning || move?.status === MoveStatus.MoveCancelling;

/** The functions that read from queues, each only once. */
export function consumersOf(queues: Queue[]): Consumer[] {
  const all = queues.flatMap((q) => q.consumers ?? []);
  return all.filter((c, i) => all.findIndex((other) => other.arn === c.arn) === i);
}

/** Returns the URL of a queue, which its view needs, or nothing if it is not in this stage. */
export function queueUrl(arn: string, { accountId, region }: Pick<Stage, "accountId" | "region">): string | undefined {
  return arn === `arn:aws:sqs:${region}:${accountId}:${nameOf(arn)}` ? `https://sqs.${region}.amazonaws.com/${accountId}/${nameOf(arn)}` : undefined;
}
