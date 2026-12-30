import { expect, test, vi } from "vitest";
import type { Subscription, SubscriptionDetails, Topic } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sns";
import { countOf, filterText, firstTime, isForeignOnly, isTopicOf, matches, pendingOf, routeOfTarget, suspectsIn, targetsOf, totalOf } from "./topics";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/sns", () => ({
  Kind: { KindFailed: "failed", KindPending: "pending", KindUnsubscribed: "unsubscribed", KindFIFO: "fifo" },
}));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs", () => ({ Kind: {}, MoveStatus: {} }));

const to = (protocol: string, name: string, pending = false) => ({ protocol, name, endpoint: name, pending }) as Subscription;
const topic = (name: string, subscriptions: Subscription[], others: number | null = null) => ({ name, fifo: name.endsWith(".fifo"), subscriptions, others }) as Topic;
const all = [
  topic("orders", [to("sqs", "Metrics"), to("email", "a@example.com"), to("email-json", "b@example.com", true)]),
  topic("prices", [], 0),
  topic("foreign", [], 2),
  topic("unknown", []),
  topic("stock.fifo", [to("sqs", "stock")]),
];
const numbers = { published: null, failed: [null, 0, 3] };

test("filters topics", () => {
  const found = (kinds: string[], search = "") => all.filter((t) => matches(t, { kinds: kinds as never, search }, t.name === "orders" ? numbers : undefined)).map((t) => t.name);
  expect(found([])).toHaveLength(5);
  expect(found(["failed"])).toEqual(["orders"]);
  expect(found(["pending"])).toEqual(["orders"]);
  expect(found(["unsubscribed"])).toEqual(["prices"]); // not where AWS does not tell
  expect(found(["fifo", "failed"])).toEqual(["orders", "stock.fifo"]);
  expect(found([], " metrics")).toEqual(["orders"]);
});

test("counts subscriptions and hides the addresses of people", () => {
  expect(all.map(countOf)).toEqual([3, 0, 2, undefined, 1]);
  expect(pendingOf(all[0]!)).toBe(1);
  const { named, emails } = targetsOf(all[0]!);
  expect([named.map((s) => s.name), emails]).toEqual([["Metrics"], 2]);
});

test("does not take unreadable subscriptions for foreign ones", () => {
  expect(all.filter((t) => isForeignOnly(t, "")).map((t) => t.name)).toEqual(["foreign"]);
  expect(all.filter((t) => isForeignOnly(t, "denied"))).toEqual([]);
});

test("adds histories", () => {
  expect([totalOf([1, null, 2]), totalOf(null)]).toEqual([3, 0]);
  expect(firstTime([null, 0, 3, 4], "2026-12-30T12:00:00Z", 300)).toBe(Date.parse("2026-12-30T12:10:00Z"));
  expect(firstTime([null, 0], "2026-12-30T12:00:00Z", 300)).toBeUndefined();
});

test("leads to targets in the same stage", () => {
  const stage = { id: "dev", accountId: "111122223333", region: "eu-central-1" };
  const route = (protocol: string, endpoint: string) => routeOfTarget({ protocol, endpoint } as Subscription, stage);
  const lambda = "arn:aws:lambda:eu-central-1:111122223333:function:check";
  expect(route("lambda", `${lambda}:live`)).toEqual({ stageId: "dev", view: "function", function: lambda });
  expect(route("sqs", "arn:aws:sqs:eu-central-1:111122223333:jobs")).toMatchObject({ view: "queue" });
  expect(route("sqs", "arn:aws:sqs:eu-central-1:444455556666:jobs")).toBeUndefined();
  expect(route("lambda", lambda.replace("111122223333", "444455556666"))).toBeUndefined();
  expect(route("https", "https://example.com")).toBeUndefined();
  expect(["arn:aws:sns:eu-central-1:111122223333:orders", "arn:aws:sns:eu-central-1:444455556666:orders", ""].map((arn) => isTopicOf(arn, stage))).toEqual([true, false, false]);
});

test("suspects the targets whose dead-letter queue has messages", () => {
  const s = (name: string, messages: number | null | undefined) => ({ name, deadLetter: messages === undefined ? null : { messages } }) as SubscriptionDetails;
  expect(suspectsIn([s("a", 0), s("b", 38), s("c", null), s("d", undefined)]).map((found) => found.name)).toEqual(["b"]);
});

test("writes filters in short", () => {
  expect(filterText('{"type":["created","shipped"],"partner":[true]}')).toBe("type: created, shipped; partner: true");
  expect(filterText('{"amount":[{"numeric":[">",0,"<=",150]}]}')).toBe("amount > 0, <= 150");
  expect(filterText('{"amount":["free",{"numeric":[">",500]}]}')).toBe("amount: free, > 500");
  expect(filterText('{"type":[{"prefix":"order-"}]}')).toBe('type: { "prefix": "order-" }');
  expect(filterText('{"$or":[{"a":["b"]},{"c":["d"]}]}')).toBe('$or: [{ "a": ["b"] }, { "c": ["d"] }]');
  expect(filterText('{"detail":{"scope":["x"]}}')).toBe('detail: { "scope": ["x"] }');
  expect(filterText("broken")).toBe("broken");
});
