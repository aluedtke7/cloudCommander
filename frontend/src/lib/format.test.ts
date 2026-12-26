import { expect, test } from "vitest";
import { accountId, duration, errorText, executionName, hoursAndMinutes, localInput, nameOf, path, shortName, taskName } from "./format";
import { regionOptions } from "./regions";

test("groups account IDs", () => {
  expect(accountId("111122223333")).toBe("1111-2222-3333");
  expect(accountId("")).toBe("");
});

test("splits durations", () => {
  expect(hoursAndMinutes(6 * 3_600_000 + 12 * 60_000 + 59_000)).toEqual({ hours: "6", minutes: "12" });
  expect(hoursAndMinutes(-5)).toEqual({ hours: "0", minutes: "0" });
});

test("reads errors", () => {
  expect(errorText(new Error("no"))).toBe("no");
  expect(errorText("no")).toBe("no");
});

test("keeps an unknown region", () => {
  expect(regionOptions("eu-central-1")[0]).toEqual(["eu-central-1", "eu-central-1 (Frankfurt)"]);
  expect(regionOptions("xx-new-1")[0]).toEqual(["xx-new-1", "xx-new-1"]);
});

test("writes durations", () => {
  expect(duration(1449, "de")).toBe("1,4 s");
  expect(duration(59_600, "en")).toBe("1 min 0 s");
  expect(duration(862_000, "en")).toBe("14 min 22 s");
  expect(duration(3 * 3_600_000 + 60_000, "en")).toBe("3 h 1 min");
  expect(duration(50 * 3_600_000, "en")).toBe("2 d 2 h");
  expect(duration(-1, "en")).toBe("0.0 s");
});

test("shortens generated names only", () => {
  expect(shortName("7f3c1e02-1111-2222-3333-444455556666_a")).toBe("7f3c1e02");
  expect(shortName("nightly-2026-12-24")).toBe("nightly-2026-12-24");
});

test("reads names from ARNs", () => {
  expect(nameOf("arn:aws:states:eu-central-1:111122223333:stateMachine:orders")).toBe("orders");
  expect(nameOf("arn:aws:ecs:eu-central-1:111122223333:task/main/abc")).toBe("abc");
});

test("writes local times for inputs", () => {
  expect(localInput(new Date(2026, 0, 5, 7, 3, 59))).toBe("2026-01-05T07:03");
  expect(new Date(localInput(new Date(2026, 11, 25, 23, 59))).getTime()).toBe(new Date(2026, 11, 25, 23, 59).getTime());
});

test("names executions and tasks", () => {
  const execution = "arn:aws:states:eu-central-1:111122223333:execution:orders:7f3c1e02-1111-2222-3333-444455556666";
  expect(executionName(execution)).toBe("orders / 7f3c1e02");
  expect(executionName(execution.replace("orders:7f3c1e02-1111-2222-3333-444455556666", "orders/Batches:batch-1"))).toBe("orders/Batches / batch-1");
  expect(path(["orders / 7f3c1e02", "Export", taskName("arn:aws:ecs:eu-central-1:111122223333:task/main/0c1d2e3f4a5b")])).toBe(
    "orders / 7f3c1e02 › Export › Task 0c1d2e3f",
  );
});
