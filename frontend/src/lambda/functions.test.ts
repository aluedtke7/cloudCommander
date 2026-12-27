import { expect, test, vi } from "vitest";
import type { Filter, Function, Numbers } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { callOfAnswer, callersOf, functionState, matches, needsNumbers, runtimeName, share, triggerText } from "./functions";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda", () => ({
  Trait: { TraitErrors: "errors", TraitThrottled: "throttled", TraitOutdated: "outdated" },
}));

test("names runtimes", () => {
  const names = ["nodejs22.x", "python3.13", "java8.al2", "dotnet8", "ruby3.4", "provided.al2023", "go1.x"].map((runtime) => runtimeName({ runtime, container: false }));
  expect(names).toEqual(["Node.js 22", "Python 3.13", "Java 8", ".NET 8", "Ruby 3.4", "Amazon Linux 2023", "go1.x"]);
  expect(runtimeName({ runtime: "", container: true })).toBe("Container");
});

test("names triggers", () => {
  const trigger = { arn: "", disabled: false };
  expect(triggerText({ ...trigger, service: "sqs", name: "jobs" })).toBe("SQS: jobs");
  expect(triggerText({ ...trigger, service: "iot", name: "" })).toBe("iot");
});

test("does not write few errors as none", () => {
  expect([share(0, 0, "de"), share(0, 10, "de"), share(7, 1284, "de"), share(3, 18402, "de"), share(1, 1, "en")]).toEqual(["0 %", "0 %", "0,5 %", "< 0,1 %", "100 %"]);
});

test("filters by traits, runtime and what is known about the triggers", () => {
  const f = { name: "order-validate", runtime: "python3.13", container: false, outdated: false } as Function;
  const numbers = { errors: 7, throttled: 0 } as Numbers;
  const passes = (change: object, n?: Numbers, sources: string[] = []) => matches(f, { traits: [], hours: 24, runtime: "", search: "", ...change } as unknown as Filter, n, sources);
  expect(passes({})).toBe(true);
  expect(passes({ traits: ["errors"] })).toBe(false); // not known yet
  expect(passes({ traits: ["errors"] }, numbers)).toBe(true);
  expect(passes({ traits: ["throttled"] }, numbers)).toBe(false);
  expect(passes({ traits: ["throttled", "errors"] }, numbers)).toBe(true);
  expect(passes({ traits: ["outdated"] }, numbers)).toBe(false);
  expect([[], ["outdated"], ["outdated", "errors"]].map((traits) => needsNumbers({ traits } as never))).toEqual([false, false, true]);
  expect([passes({ runtime: "Python 3.13" }), passes({ runtime: "Java 21" })]).toEqual([true, false]);
  expect([passes({ search: " ORDER" }), passes({ search: "jobs" }), passes({ search: "jobs" }, undefined, ["SQS: jobs"])]).toEqual([true, false, true]);
});

test("knows the state of a function", () => {
  const states = [["Active", "Successful"], ["Active", "InProgress"], ["Active", "Failed"], ["Pending", "InProgress"], ["Failed", "Failed"], ["Inactive", "Successful"]];
  expect(states.map(([state, update]) => functionState({ state, update } as never))).toEqual(["active", "updating", "updateFailed", "creating", "functionFailed", "inactive"]);
});

test("finds the state machines that invoke a function", () => {
  const f = { arn: "arn:aws:lambda:eu-central-1:111122223333:function:orders", name: "orders" };
  const callers = [
    { function: f.arn, stateMachine: "a" },
    { function: "orders", stateMachine: "a" },
    { function: "orders", stateMachine: "b" },
    { function: "arn:aws:lambda:eu-central-1:444455556666:function:orders", stateMachine: "c" },
  ];
  expect(callersOf(f, callers)).toEqual(["a", "b"]);
});

test("looks for the log of an answer by its ID, even if the clock is wrong", () => {
  const answer = { requestId: "id-1", payload: "null", failed: true, report: null, started: "2026-12-27T14:00:00Z", stopped: "2026-12-27T14:00:03Z" };
  expect(callOfAnswer("orders", answer)).toEqual({
    function: "orders",
    requestId: "id-1",
    started: "2026-12-27T13:55:00.000Z",
    stopped: "2026-12-27T14:05:03.000Z",
    failed: true,
  });
});
