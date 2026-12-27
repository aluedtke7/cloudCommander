import { beforeEach, expect, test, vi } from "vitest";
import { change, fit, Floating, type Grip } from "./floating.svelte";

const screen = { width: 1000, height: 800 };
const rect = { x: 100, y: 100, width: 500, height: 400 };
const stored = new Map<string, string>();

beforeEach(() => {
  stored.clear();
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => stored.set(key, value),
    removeItem: (key: string) => stored.delete(key),
  });
  const page = new EventTarget();
  vi.stubGlobal("innerWidth", screen.width);
  vi.stubGlobal("innerHeight", screen.height);
  vi.stubGlobal("addEventListener", page.addEventListener.bind(page));
  vi.stubGlobal("dispatchEvent", page.dispatchEvent.bind(page));
});

test("moves a window, but not off the screen", () => {
  expect(change(rect, "move", 50, -30, screen)).toEqual({ ...rect, x: 150, y: 70 });
  expect(change(rect, "move", 9999, -9999, screen)).toEqual({ ...rect, x: 500, y: 0 });
});

test("resizes a window at its edges", () => {
  expect(change(rect, "se", 50, 60, screen)).toEqual({ x: 100, y: 100, width: 550, height: 460 });
  expect(change(rect, "nw", 50, 60, screen)).toEqual({ x: 150, y: 160, width: 450, height: 340 });
  expect(change(rect, "e", 50, 60, screen)).toEqual({ ...rect, width: 550 });
});

test("keeps the opposite edge when a window gets no smaller", () => {
  expect(change(rect, "nw", 9999, 9999, screen)).toEqual({ x: 240, y: 280, width: 360, height: 220 });
  expect(change(rect, "se", 9999, 9999, screen)).toEqual({ x: 100, y: 100, width: 900, height: 700 });
});

test("fits a window into a smaller screen", () => {
  expect(fit(rect, { width: 550, height: 300 })).toEqual({ x: 50, y: 0, width: 500, height: 300 });
});

const pointer = (type: string, clientX: number, clientY: number, buttons = 1) => Object.assign(new Event(type), { clientX, clientY, buttons, button: 0 }) as unknown as PointerEvent;
const element = { getBoundingClientRect: () => rect } as unknown as HTMLElement;
const press = (window: Floating, grip: Grip) => window.press(pointer("pointerdown", 10, 10), grip, element);

test("remembers where the user has put it, until it is reset", () => {
  const window = new Floating("json");
  press(window, "move");
  dispatchEvent(pointer("pointermove", 30, 40));
  dispatchEvent(pointer("pointerup", 30, 40, 0));
  dispatchEvent(pointer("pointermove", 500, 500));
  const moved = { ...rect, x: 120, y: 130 };
  expect([window.rect, new Floating("json").rect]).toEqual([moved, moved]);
  window.reset();
  expect([window.rect, new Floating("json").rect]).toEqual([undefined, undefined]);
});

test("a click alone changes nothing", () => {
  const window = new Floating("json");
  press(window, "move");
  dispatchEvent(pointer("pointerup", 10, 10, 0));
  expect([window.rect, stored.size]).toEqual([undefined, 0]);
});

test("ignores what it cannot read", () => {
  for (const text of ["", "x", "[]", '{"x":1}', '{"x":1,"y":1,"width":5,"height":5}', '{"x":null,"y":1,"width":500,"height":500}']) {
    stored.set("json", text);
    expect(new Floating("json").rect).toBeUndefined();
  }
});
