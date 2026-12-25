import { expect, test } from "vitest";
import { translate } from "./i18n";

test("uses the language", () => {
  expect(translate("de", "settings.title")).toBe("Einstellungen");
  expect(translate("en", "settings.title")).toBe("Settings");
});

test("fills placeholders", () => {
  expect(translate("en", "settings.systemValue", { value: "English" })).toBe("Same as system (English)");
});

test("inserts values literally", () => {
  expect(translate("en", "settings.saveFailed", { error: "$& {value}" })).toBe(
    "The settings could not be saved: $& {value}",
  );
});

test("keeps a placeholder without a value", () => {
  expect(translate("en", "settings.systemValue")).toBe("Same as system ({value})");
});
