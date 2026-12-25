import { Events } from "@wailsio/runtime";
import { Service, type Settings, type View } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/settings";
import { translate, type Key } from "./i18n";

const darkSystem = window.matchMedia("(prefers-color-scheme: dark)");

/** The settings as Go reports them, applied to this window. */
class Preferences {
  view = $state.raw<View>()!;

  async load() {
    // Subscribe first, so that no change gets lost in between.
    Events.On("settings:changed", (event) => this.#apply(event.data));
    darkSystem.addEventListener("change", () => this.#applyTheme());
    this.#apply(await Service.Get());
  }

  async save(settings: Settings) {
    await Service.Save(settings);
  }

  #apply(view: View) {
    this.view = view;
    const root = document.documentElement;
    root.lang = view.activeLanguage;
    root.dataset.style = view.activeStyle;
    this.#applyTheme();
  }

  #applyTheme() {
    const { theme } = this.view.settings;
    const dark = theme === "system" ? darkSystem.matches : theme === "dark";
    document.documentElement.dataset.theme = dark ? "dark" : "light";
  }
}

export const preferences = new Preferences();

/** Translates key into the active language. */
export function t(key: Key, values?: Record<string, string>): string {
  return translate(preferences.view.activeLanguage === "de" ? "de" : "en", key, values);
}
