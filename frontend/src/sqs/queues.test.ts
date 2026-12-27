import { expect, test, vi } from "vitest";
import type { Numbers, Queue } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
import { ageOf, consumersOf, isBehind, isMoving, matches, queueUrl, span } from "./queues";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs", () => ({
  Kind: { KindBacklog: "backlog", KindDeadLetters: "deadLetters", KindFIFO: "fifo", KindUnprotected: "unprotected" },
  MoveStatus: { MoveRunning: "RUNNING", MoveCancelling: "CANCELLING" },
}));

const queue = (name: string, more: Partial<Queue> = {}) =>
  ({ url: `u/${name}`, name, error: "", fifo: false, ready: 0, inFlight: 0, deadLetter: null, sources: [], consumers: [], ...more }) as Queue;
const consumer = (name: string) => ({ arn: `arn:${name}`, name, batchSize: 10, disabled: false });
const age = (seconds: number | null) => ({ age: seconds, ready: [] }) as Numbers;

const orders = queue("orders", { ready: 14, deadLetter: { url: "u/orders-dlq", name: "orders-dlq", maxReceives: 5 }, consumers: [consumer("Validate")] });
const letters = queue("orders-dlq", { ready: 3, sources: [{ url: "u/orders", name: "orders" }] });
const invoices = queue("invoices.fifo", { fifo: true, inFlight: 1 });
const all = [orders, letters, invoices];
const found = (kinds: string[], search = "", numbers: Record<string, Numbers> = {}) =>
  all.filter((q) => matches(q, { kinds: kinds as never, search }, numbers[q.name], all)).map((q) => q.name);

test("filters queues", () => {
  expect(found([])).toEqual(["orders", "orders-dlq", "invoices.fifo"]);
  expect(found(["deadLetters"])).toEqual(["orders"]);
  expect(found(["fifo"])).toEqual(["invoices.fifo"]);
  expect(found(["unprotected"])).toEqual(["invoices.fifo"]);
  expect(found(["fifo", "deadLetters"])).toEqual(["orders", "invoices.fifo"]);
  expect(found([], " valid")).toEqual(["orders"]);
  expect(found(["backlog"], "", { orders: age(599), "orders-dlq": age(9999), "invoices.fifo": age(600) })).toEqual(["invoices.fifo"]);
});

test("ignores the age of messages that are gone", () => {
  expect(ageOf(queue("empty"), age(700))).toBeUndefined();
  expect(isBehind(queue("empty"), age(700))).toBe(false);
  expect(ageOf(orders, age(null))).toBeUndefined();
  expect(ageOf(orders, age(0))).toBe(0);
});

test("a dead-letter queue that cannot be read is not empty", () => {
  const unreadable = [orders, { ...letters, error: "denied" }];
  expect(matches(orders, { kinds: ["deadLetters" as never], search: "" }, undefined, unreadable)).toBe(false);
});

test("writes spans", () => {
  expect([0, 8, 30, 90, 3600, 11520, 345600, 1209600].map((s) => span(s, "de"))).toEqual(["0 s", "8 s", "30 s", "1 min 30 s", "1 h", "3 h 12 min", "4 d", "14 d"]);
});

test("knows whether messages are moving", () => {
  expect([undefined, null, { status: "RUNNING" }, { status: "CANCELLING" }, { status: "COMPLETED" }].map((m) => isMoving(m as never))).toEqual([false, false, true, true, false]);
});

test("names every consumer once", () => {
  expect(consumersOf([orders, orders, queue("other", { consumers: [consumer("b")] })]).map((c) => c.name)).toEqual(["Validate", "b"]);
});

test("only links to queues of the same stage", () => {
  const stage = { accountId: "111122223333", region: "eu-central-1" };
  expect(queueUrl("arn:aws:sqs:eu-central-1:111122223333:orders", stage)).toBe("https://sqs.eu-central-1.amazonaws.com/111122223333/orders");
  expect(queueUrl("arn:aws:sqs:eu-west-1:111122223333:orders", stage)).toBeUndefined();
  expect(queueUrl("arn:aws:sqs:eu-central-1:444455556666:orders", stage)).toBeUndefined();
  expect(queueUrl("arn:aws:sns:eu-central-1:111122223333:orders", stage)).toBeUndefined();
});
