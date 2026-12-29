import { beforeEach, expect, test, vi } from "vitest";
import { keysOf, withKeys } from "./shortcuts";
import { translate, type Key } from "./i18n";

const system = vi.hoisted(() => ({ name: "", language: "en" as "de" | "en" }));
vi.mock("@wailsio/runtime", () => ({ System: { IsMac: () => system.name === "mac", IsWindows: () => system.name === "windows" } }));
vi.mock("./preferences.svelte", () => ({ t: (key: Key) => translate(system.language, key) }));

beforeEach(() => Object.assign(system, { name: "linux", language: "en" }));

test("names the keys of the system", () => {
  expect(withKeys("Back", "back")).toBe("Back (Alt+←)");
  system.name = "mac";
  expect(withKeys("Back", "back")).toBe("Back (⌥←)");
});

test("names the keys in the language of the user", () => {
  expect(keysOf("showTabs")).toBe("Ctrl+Shift+T");
  system.language = "de";
  expect(keysOf("showTabs")).toBe("Strg+Umschalt+T");
  expect(keysOf("previous")).toBe("Umschalt+F8");
});

test("leaves out keys that do not work on Windows", () => {
  expect(withKeys("Settings", "settings")).toBe("Settings (Ctrl+,)");
  system.name = "windows";
  expect(withKeys("Settings", "settings")).toBe("Settings");
});
