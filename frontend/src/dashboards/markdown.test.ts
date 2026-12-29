import { expect, test } from "vitest";
import { isHeading, readMarkdown, spans } from "./markdown";

test("reads parts of a line", () => {
  expect(spans("a **b** `c*d*` *e* f")).toEqual([
    { text: "a " }, { text: "b", style: "strong" }, { text: " " }, { text: "c*d*", style: "code" }, { text: " " }, { text: "e", style: "em" }, { text: " f" },
  ]);
  expect(spans("[Runbook](https://example.com/a) [button:primary:Go](https://example.com)")).toEqual([
    { text: "Runbook", link: "https://example.com/a" }, { text: " " }, { text: "Go", link: "https://example.com", button: true },
  ]);
  expect(spans("2 * 3 * 4")).toEqual([{ text: "2 * 3 * 4" }]);
});

test("does not link to anything but web pages", () => {
  expect(spans("[x](javascript:alert) [y](file:///etc)")).toEqual([{ text: "x" }, { text: " " }, { text: "y" }]);
});

test("reads blocks", () => {
  const text = "# Title #\nfirst\nsecond\n\n- a\n* b\n1. c\n---\n```\n# code\n```\n| h | i |\n|---|:-:|\n| 1 | 2 |\n<b>x</b>";
  expect(readMarkdown(text)).toEqual([
    { kind: "heading", level: 1, spans: [{ text: "Title" }] },
    { kind: "paragraph", spans: [{ text: "first second" }] },
    { kind: "list", ordered: false, items: [[{ text: "a" }], [{ text: "b" }]] },
    { kind: "list", ordered: true, items: [[{ text: "c" }]] },
    { kind: "rule" },
    { kind: "code", text: "# code" },
    { kind: "table", head: [[{ text: "h" }], [{ text: "i" }]], rows: [[[{ text: "1" }], [{ text: "2" }]]] },
    { kind: "paragraph", spans: [{ text: "<b>x</b>" }] },
  ]);
  expect(readMarkdown("```\nopen")).toEqual([{ kind: "code", text: "open" }]);
  expect(readMarkdown("")).toEqual([]);
});

test("tells headings from other texts", () => {
  for (const text of ["# Orders", "## Orders\n### Details\n---", "**Orders**"]) expect(isHeading(text)).toBe(true);
  for (const text of ["", "---", "Orders", "# Orders\nSee the runbook", "**Orders** and more"]) expect(isHeading(text)).toBe(false);
});
