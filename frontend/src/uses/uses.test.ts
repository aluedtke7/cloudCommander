import { expect, test } from "vitest";
import type { Use } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/uses";
import { usersOf } from "./uses";

test("names everyone who is affected by a change once", () => {
  const use = (name: string, atStart: boolean, selector = "") => ({ name, atStart, selector }) as Use;
  const uses = { uses: [use("api", true), use("api", true), use("validate", false), use("fixed", true, "5")], error: "" };
  expect(usersOf(uses, false)).toEqual({ atStart: ["api"], itself: ["validate"], complete: true });
  expect(usersOf(uses, true).atStart).toEqual(["api", "fixed"]);
  expect(usersOf({ uses: null, error: "denied" }, true)).toEqual({ atStart: [], itself: [], complete: false });
  expect(usersOf(undefined, true).complete).toBe(false);
});
