import { expect, test, vi } from "vitest";
import type { Check, Details, Filter, Instance } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ec2";
import { confirmationOf, consoleLines, isChanging, matches, shortId, stopWarnings, summary } from "./instances";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/ec2", () => ({
  CheckState: { CheckPassed: "passed", CheckFailed: "failed", CheckStarting: "starting", CheckUnknown: "unknown" },
  Kind: { KindRunning: "running", KindStopped: "stopped", KindImpaired: "impaired" },
}));

const checks = (...states: string[]) => states.map((state) => ({ state })) as Check[];
const instance = (change: object) =>
  ({ id: "i-0a1b2c3d4e5f63c02", name: "batch-worker-2", state: "running", privateIp: "10.0.0.2", publicIp: "", group: "batch", tags: [{ key: "team", value: "Orders" }], checks: null, ...change }) as Instance;

test("finds instances by what the user may know about them", () => {
  const finds = (search: string, ...kinds: string[]) => matches(instance({ checks: checks("passed", "failed") }), { search, kinds } as Filter);
  expect(["worker", "3C02", "10.0.0.2", "orders", "team=orders", "batch", ""].map((search) => finds(search))).toEqual(Array(7).fill(true));
  expect(finds("10.0.0.3")).toBe(false);
  expect([finds("", "running"), finds("", "stopped"), finds("", "stopped", "impaired")]).toEqual([true, false, true]);
});

test("sums up the checks in the worst state", () => {
  const sum = (...states: string[]) => summary(checks(...states));
  expect(sum("passed", "passed")).toEqual({ state: "passed", passed: 2, total: 2 });
  expect(sum("starting", "failed", "passed")).toEqual({ state: "failed", passed: 1, total: 3 });
  expect([sum("passed", "starting")?.state, sum("passed", "unknown")?.state]).toEqual(["starting", "unknown"]);
  expect([sum(), summary(null)]).toEqual([undefined, undefined]);
});

test("looks more often while something changes", () => {
  expect([instance({ state: "pending" }), instance({ checks: checks("starting") }), instance({ checks: checks("passed") }), instance({ state: "stopped" })].map(isChanging)).toEqual([true, true, false, false]);
});

test("reads the console output", () => {
  const text = "\u001b[0;32m  OK  \u001b[0m Started sshd\r\n[ 12.3] kernel: Out of memory: Killed process 2114\n[WARN] disk\n\nlogin:\n\n";
  expect(consoleLines(text)).toEqual([
    { text: "  OK   Started sshd", level: undefined },
    { text: "[ 12.3] kernel: Out of memory: Killed process 2114", level: "error" },
    { text: "[WARN] disk", level: "warn" },
    { text: "", level: undefined },
    { text: "login:", level: undefined },
  ]);
  expect(consoleLines("")).toEqual([]);
});

test("shortens IDs", () => {
  expect([shortId("i-0a1b2c3d4e5f63c02"), shortId("i-12345678")]).toEqual(["i-0a1b…3c02", "i-12345678"]);
});

test("warns about what a stop may cost", () => {
  const warnings = (change: object, instanceChange: object = {}) =>
    stopWarnings({ instance: instance({ group: "", ...instanceChange }), hardware: { instanceStore: false }, volumes: [{ deletedWithInstance: true }], ...change } as unknown as Details);
  expect(warnings({})).toEqual([]);
  expect(warnings({}, { group: "batch" })).toEqual(["halt.groupVolumes"]);
  expect(warnings({ volumes: null }, { group: "batch", publicIp: "192.0.2.1" })).toEqual(["halt.group", "halt.address"]);
  expect([warnings({ hardware: { instanceStore: true } }), warnings({ hardware: null })]).toEqual([["halt.store"], ["halt.storeUnknown"]]);
});

test("asks for the same name as Go", () => {
  expect([confirmationOf(instance({})), confirmationOf(instance({ name: "" }))]).toEqual(["batch-worker-2", "4e5f63c02".slice(-8)]);
});
