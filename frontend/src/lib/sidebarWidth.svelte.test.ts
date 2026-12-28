import { beforeEach, expect, test, vi } from "vitest";
import { SidebarWidth } from "./sidebarWidth.svelte";

const stored = new Map<string, string>();

beforeEach(() => {
  stored.clear();
  vi.stubGlobal("innerWidth", 1200);
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => stored.set(key, value),
    removeItem: (key: string) => stored.delete(key),
  });
});

test("remembers the width until it is reset", () => {
  const sidebar = new SidebarWidth();
  expect(sidebar.value).toBeUndefined();
  sidebar.change(300.4);
  expect([sidebar.value, new SidebarWidth().value]).toEqual([300, 300]);
  sidebar.reset();
  expect([sidebar.value, new SidebarWidth().value]).toEqual([undefined, undefined]);
});

test("gets neither too narrow nor too wide", () => {
  const sidebar = new SidebarWidth();
  sidebar.change(10);
  expect(sidebar.value).toBe(220);
  sidebar.change(9999);
  expect(sidebar.value).toBe(480);
  vi.stubGlobal("innerWidth", 700);
  sidebar.change(9999);
  expect(sidebar.value).toBe(350);
});

test("ignores what it cannot read", () => {
  for (const text of ["", "x", "5", "99999", "null"]) {
    stored.set("sidebar.width", text);
    expect(new SidebarWidth().value).toBeUndefined();
  }
});
