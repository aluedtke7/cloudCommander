import { expect, test } from "vitest";
import { accountId, errorText, hoursAndMinutes } from "./format";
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
