import { expect, test } from "vitest";
import { secretName, bytes, roleOf, accountId, duration, errorText, executionName, hoursAndMinutes, localInput, nameOf, path, shortName, taskName, milliseconds, repositoryName } from "./format";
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

test("writes sizes", () => {
  expect([0, 1023, 1536, 5 * 1024 ** 3, 2 ** 52].map((n) => bytes(n, "de"))).toEqual(["0 B", "1.023 B", "1,5 KB", "5 GB", "4.096 TB"]);
});

test("names who is signed in", () => {
  const session = "arn:aws:sts::111122223333:assumed-role/";
  expect(roleOf(`${session}AWSReservedSSO_OperationsAccess_0123456789abcdef/anna`)).toBe("OperationsAccess");
  expect(roleOf(`${session}deploy_team/anna`)).toBe("deploy_team");
  expect(roleOf("arn:aws:iam::111122223333:user/anna")).toBe("anna");
  expect(roleOf("arn:aws:iam::111122223333:user/team/anna")).toBe("anna");
  expect(roleOf("arn:aws:iam::111122223333:root")).toBe("arn:aws:iam::111122223333:root");
});

test("writes very short durations in milliseconds", () => {
  expect([0.4, 9.84, 198.4, 999.4, 999.6, 11_400].map((ms) => milliseconds(ms, "de"))).toEqual(["0,4 ms", "9,8 ms", "198 ms", "999 ms", "1,0 s", "11 s"]);
});

test("keeps the slashes in the name of a repository", () => {
  expect(repositoryName("arn:aws:ecr:eu-central-1:111122223333:repository/base/python")).toBe("base/python");
});

test("names secrets without what AWS adds", () => {
  const arn = "arn:aws:secretsmanager:eu-central-1:111122223333:secret:";
  expect(["orders/db-AbC123", "api-token-x9Y8z7", "a-secret-Qwerty"].map((s) => secretName(arn + s))).toEqual(["orders/db", "api-token", "a-secret"]);
});
