import { expect, test } from "vitest";
import { breaksJson, withLineBreaksOf } from "./edit";

test("keeps the line breaks of the old value", () => {
  expect(withLineBreaksOf("a\r\nb", "a\nc\n")).toBe("a\r\nc\r\n");
  expect(withLineBreaksOf("a\nb", "a\nc")).toBe("a\nc");
});

test("leaves a value alone that nobody has edited", () => {
  for (const value of ["a\r\nb", "a\r\nb\nc", "a\nb", ""]) {
    expect(withLineBreaksOf(value, value)).toBe(value);
    expect(withLineBreaksOf(value, value.replaceAll("\r\n", "\n"))).toBe(value); // as the text field has it
  }
  expect(withLineBreaksOf("a\r\nb", "a\r\nbc")).toBe("a\r\nbc");
});

test("notices broken JSON", () => {
  expect(breaksJson('{"a": 1}', '{"a": 1')).toBe(true);
  expect(breaksJson('{"a": 1}', "[]")).toBe(false);
  expect(breaksJson("40", "forty")).toBe(false);
  expect(breaksJson("{not json", "x")).toBe(false);
});
