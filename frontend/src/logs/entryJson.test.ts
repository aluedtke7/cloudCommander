import { expect, test } from "vitest";
import { findJson } from "./entryJson";

const json = (message: string) => findJson(message)?.json;

test("finds JSON in log entries", () => {
  expect(findJson('{"level":"info","a":{"b":[1,2]}}')).toEqual({ before: "", json: '{"level":"info","a":{"b":[1,2]}}', after: "" });
  expect(findJson('2026-12-24 INFO [main] order {"id":1,"text":"} \\" ]"} done')).toEqual({
    before: "2026-12-24 INFO [main] order",
    json: '{"id":1,"text":"} \\" ]"}',
    after: "done",
  });
  expect(json('items: [{"id":1},{"id":2}]')).toBe('[{"id":1},{"id":2}]');
  expect(json("[1,2]")).toBe("[1,2]");
  expect(json('first {broken then {"ok":true}')).toBe('{"ok":true}');
  expect(json('first {broken} then {"ok":true}')).toBe('{"ok":true}');
});

test("leaves entries without JSON alone", () => {
  for (const message of ["", "INFO done", "[7] started", "[error] no", "{}", "[]", "{a: 1}", "{", '{"cut off":', "}{"]) {
    expect(json(message)).toBeUndefined();
  }
});

test("is quick with long entries", () => {
  const start = performance.now();
  expect(json("[".repeat(200_000))).toBeUndefined();
  expect(performance.now() - start).toBeLessThan(1000);
});
