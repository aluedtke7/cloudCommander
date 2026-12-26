import { expect, test } from "vitest";
import { clean, findLevel, level, merge, type LogLine } from "./lines";

const line = (time: number, message: string): LogLine => ({ id: time, time, message, source: 0 });
const text = (lines: LogLine[]) => lines.map((l) => l.message).join("");

test("merges the lines of several streams by time", () => {
  const lines = [line(1, "a"), line(3, "c")];
  expect(text(merge(lines, [line(2, "b"), line(4, "d")], false))).toBe("abcd");
  expect(text(merge(lines, [line(0, "x"), line(1, "y")], true))).toBe("xyac");
  expect(text(merge(lines, [line(3, "d")], false))).toBe("acd");
  expect(merge(lines, [], false)).toBe(lines);
});

test("removes colours and line breaks", () => {
  expect(clean("\u001b[31mERROR\u001b[0m no\r\n")).toBe("ERROR no");
  expect(clean("  two\nlines\n")).toBe("  two\nlines");
});

test("recognises serious lines", () => {
  expect(level("2026-12-24 ERROR no connection")).toBe("error");
  expect(level('{"time":1,"level":"warning","msg":"slow"}')).toBe("warn");
  expect(level('{"level":"info","msg":"0 ERROR lines"}')).toBeUndefined();
  expect(level("INFO no ERROR found")).toBeUndefined();
  expect(level("the error page was shown")).toBeUndefined();
  expect(level('time=2026-12-24T02:00:00Z level=error msg="no connection"')).toBe("error");
  expect(level('level="warning" msg=slow')).toBe("warn");
  expect(level("level=info msg=ERROR")).toBeUndefined();
  expect(level("2026/12/24 02:00:00 [error] 7#7: *1 connect() failed")).toBe("error");
  expect(level('{"level":50,"time":1,"msg":"no"}')).toBe("error");
  expect(level('{"level":40,"msg":"slow"}')).toBe("warn");
  expect(level('{"level":30,"msg":"ERROR 0"}')).toBeUndefined();
});

test("finds the next serious line in both directions", () => {
  const lines = [undefined, "warn", undefined, "error", "warn", undefined].map((level, i) => ({ ...line(i, ""), level }) as LogLine);
  const next = (from: number) => findLevel(lines, ["error", "warn"], from, 1);
  const previous = (from: number) => findLevel(lines, ["error", "warn"], from, -1);
  expect([next(-1), next(1), next(3), next(4), next(5)]).toEqual([1, 3, 4, -1, -1]);
  expect([previous(6), previous(4), previous(3), previous(1), previous(0)]).toEqual([4, 3, 1, -1, -1]);
  expect([findLevel(lines, ["error"], -1, 1), findLevel(lines, ["error"], 3, 1), findLevel(lines, [], -1, 1)]).toEqual([3, -1, -1]);
  expect(findLevel([], ["error"], -1, 1)).toBe(-1);
});
