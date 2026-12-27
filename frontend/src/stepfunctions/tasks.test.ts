import { expect, test } from "vitest";
import type { Invocation, State, Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { functionArn, invocationName, mayStillAppear, notable, runsInMapRun } from "./tasks";

const listed = (name: string, service: string, depth = 0) => ({ state: { name, service } as State, depth });
const counts = (succeeded: number) => ({ succeeded, failed: 0, aborted: 0, running: 0, started: 0 });
const step = (name: string, status: string, tasks = 0, executions = 0): [string, Step] => [
  name,
  { name, status, counts: counts(tasks), executionCounts: counts(executions) } as unknown as Step,
];

test("shows steps with ECS tasks and the cause of a failure", () => {
  const states = [listed("load", "lambda"), listed("export", "states"), listed("map", ""), listed("work", "ecs", 1), listed("end", "")];
  const steps = new Map([step("load", "succeeded"), step("export", "succeeded", 2), step("map", "failed"), step("work", "failed"), step("end", "failed")]);
  const { ecs, shown, first } = notable(states, steps);
  const names = (list: typeof states) => list.map((s) => s.state.name);
  expect(names(ecs)).toEqual(["export", "work"]);
  expect(names(shown)).toEqual(["export", "map", "work", "end"]);
  expect(first?.state.name).toBe("work");
  expect(notable([listed("load", "lambda")], steps).first).toBeUndefined();
});

test("shows steps that only start state machines", () => {
  const states = [listed("load", "lambda"), listed("update", "states")];
  const { ecs, shown, first } = notable(states, new Map([step("load", "succeeded"), step("update", "succeeded", 0, 3)]));
  expect([ecs.length, shown.length, first?.state.name]).toEqual([0, 1, "update"]);
});

test("knows which steps run in child executions", () => {
  const listed = (name: string, depth: number, distributed = false) => ({ state: { name, distributed } as State, depth });
  const states = [listed("a", 0), listed("inline", 0), listed("b", 1), listed("map", 0, true), listed("c", 1), listed("d", 2), listed("e", 1), listed("f", 0)];
  expect(states.map((s) => s.state.name).filter((n) => runsInMapRun(states, n))).toEqual(["c", "d", "e"]);
  expect(runsInMapRun(states, "")).toBe(false);
});

test("knows where the function of a step is", () => {
  const execution = "arn:aws:states:eu-central-1:111122223333:execution:orders:1";
  const arn = "arn:aws:lambda:eu-central-1:111122223333:function:orders";
  expect(["orders", arn, arn.replace("111122223333", "444455556666"), arn.replace("eu-central-1", "us-east-1"), ""].map((name) => functionArn(name, execution))).toEqual([arn, arn, "", "", ""]);
});

test("names invocations without an ID by their number", () => {
  expect([invocationName({ requestId: "5d02a1b0-7a13" } as Invocation, 0), invocationName({ requestId: "" } as Invocation, 1)]).toEqual(["5d02a1b0", "#2"]);
});

test("looks for a log only as long as it may appear", () => {
  const at = (seconds: number) => new Date(seconds * 1000).toISOString();
  const invocation = (state: string, stopped: string | null) => ({ state, started: at(0), stopped }) as Invocation;
  const waits = [invocation("running", null), invocation("succeeded", at(500)), invocation("succeeded", at(100)), invocation("started", null)].map((i) => mayStillAppear(i, 600_000));
  expect(waits).toEqual([true, true, false, false]);
});
