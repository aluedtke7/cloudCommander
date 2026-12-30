import { expect, test } from "vitest";
import { fitsType, MessageDraft, type DraftAttribute } from "./messageDraft.svelte";

const attribute = (name: string, value: string, type: DraftAttribute["type"] = "String"): DraftAttribute => ({ name, type, value });

test("needs a content, and complete attributes with different names", () => {
  const draft = new MessageDraft(false, false);
  expect([draft.valid, draft.deduplication]).toEqual([false, ""]);
  draft.body = "text";
  draft.attributes = [attribute("", "")];
  expect([draft.valid, draft.filled]).toEqual([true, []]);
  for (const wrong of [[attribute("a", "")], [attribute("", "b")], [attribute("a", "1"), attribute("a", "2")], [attribute("a", "many", "Number")]]) {
    draft.attributes = wrong;
    expect(draft.valid).toBe(false);
  }
});

test("a FIFO queue or topic needs a group and an ID", () => {
  const draft = new MessageDraft(true, false);
  draft.body = "text";
  expect([draft.valid, draft.deduplication.length]).toEqual([false, 32]);
  draft.group = "g";
  expect(draft.valid).toBe(true);
  draft.deduplication = "";
  expect(draft.valid).toBe(false);
  const other = new MessageDraft(true, true);
  other.body = other.group = "x";
  expect([other.valid, other.deduplication]).toEqual([true, ""]);
});

test("checks values against their type", () => {
  expect([attribute("a", "5.5", "Number"), attribute("a", '"5"', "Number"), attribute("a", '["x",1]', "String.Array"), attribute("a", "x", "String.Array")].map(fitsType)).toEqual([true, false, true, false]);
});
