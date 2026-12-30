import { beforeEach, expect, test, vi } from "vitest";
import { isContentCommand, contentMenu, type Content } from "./contentMenu.svelte";

const mock = vi.hoisted(() => ({ SetText: vi.fn() }));
vi.mock("@wailsio/runtime", () => ({ Clipboard: mock }));

const content: Content = { stageId: "dev", name: "orders/db", load: vi.fn() };
let selected = "";
const setProperty = vi.fn();
const event = { button: 2, currentTarget: { style: { setProperty } } } as unknown as MouseEvent & { currentTarget: HTMLElement };

beforeEach(() => {
  vi.clearAllMocks();
  selected = "";
  contentMenu.opened = undefined;
  vi.stubGlobal("getSelection", () => ({ containsNode: () => true, toString: () => selected, removeAllRanges: vi.fn() }));
});

test("opens the content that the menu is about", () => {
  contentMenu.offer(event, content);
  expect(setProperty).toHaveBeenCalledWith("--custom-contextmenu", "content");
  expect(contentMenu.opened).toBeUndefined();
  contentMenu.run("showContent");
  expect(contentMenu.opened).toBe(content);
});

test("offers only what applies", () => {
  const menuFor = (selection: string, ...args: [Content | undefined, string?]) => {
    selected = selection;
    contentMenu.rememberSelection(event);
    contentMenu.offer(event, ...args);
    return setProperty.mock.lastCall![1] as string;
  };
  expect([menuFor("", content), menuFor("a", content), menuFor("", undefined, "value"), menuFor("a", undefined), menuFor("", undefined)]).toEqual([
    "content",
    "content-copy",
    "content-text",
    "content-text",
    "",
  ]);
});

test("copies the selected text, or else the value", () => {
  for (const [selection, want] of [["", "value"], ["alu", "alu"]] as const) {
    selected = selection;
    contentMenu.rememberSelection(event);
    contentMenu.offer(event, content, "value");
    expect(setProperty).toHaveBeenLastCalledWith("--custom-contextmenu", "content-copy");
    contentMenu.run("copyContent");
    expect(mock.SetText).toHaveBeenLastCalledWith(want);
  }
  expect(["showContent", "copyContent", "copy"].map(isContentCommand)).toEqual([true, true, false]);
});
