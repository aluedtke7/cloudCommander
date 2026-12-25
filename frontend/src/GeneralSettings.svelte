<script lang="ts">
  import { System } from "@wailsio/runtime";
  import { Icon, Language, Style, Theme, type Settings } from "../bindings/github.com/aluedtke7/cloudCommander/internal/settings";
  import flat from "./icons/flat.png";
  import glass from "./icons/glass.png";
  import neon from "./icons/neon.png";
  import type { Key } from "./lib/i18n";
  import { preferences, t } from "./lib/preferences.svelte";

  let { value, onchange }: { value: Settings; onchange: (next: Settings) => void } = $props();

  const system = (key: Key) => t("settings.systemValue", { value: t(key) });
  const languages = $derived([
    [Language.LanguageSystem, system(preferences.view.systemLanguage === "de" ? "settings.language.de" : "settings.language.en")],
    [Language.LanguageGerman, t("settings.language.de")],
    [Language.LanguageEnglish, t("settings.language.en")],
  ]);
  const styles = $derived([
    [Style.StyleSystem, system(preferences.view.systemStyle === "macos" ? "settings.style.macos" : "settings.style.classic")],
    [Style.StyleMac, t("settings.style.macos")],
    [Style.StyleClassic, t("settings.style.classic")],
  ]);
  const themes = $derived([
    [Theme.ThemeSystem, t("settings.system")],
    [Theme.ThemeLight, t("settings.theme.light")],
    [Theme.ThemeDark, t("settings.theme.dark")],
  ]);
  const icons = $derived([
    [Icon.IconGlass, t("settings.icon.glass"), glass],
    [Icon.IconFlat, t("settings.icon.flat"), flat],
    [Icon.IconNeon, t("settings.icon.neon"), neon],
  ] as const);
</script>

{#snippet choice(id: "language" | "style" | "theme", options: string[][])}
  <div class="row">
    <label for={id}>{t(`settings.${id}`)}</label>
    <select {id} value={value[id]} onchange={(e) => onchange({ ...value, [id]: e.currentTarget.value })}>
      {#each options as [option, label] (option)}
        <option value={option}>{label}</option>
      {/each}
    </select>
  </div>
{/snippet}

<fieldset>
  <legend>{t("settings.appearance")}</legend>
  {@render choice("language", languages)}
  {@render choice("style", styles)}
  {@render choice("theme", themes)}
  <!-- On Linux the icon comes from the .desktop file, a running app cannot change it. -->
  {#if !System.IsLinux()}
    <div class="row" role="radiogroup" aria-labelledby="icon-label" aria-describedby="icon-note">
      <div>
        <span id="icon-label">{t("settings.icon")}</span>
        <p id="icon-note">{t("settings.icon.note")}</p>
      </div>
      <div class="icons">
        {#each icons as [icon, label, image] (icon)}
          <label>
            <img src={image} alt="" />
            <span>
              <input type="radio" name="icon" checked={value.icon === icon} onchange={() => onchange({ ...value, icon })} />
              {label}
            </span>
          </label>
        {/each}
      </div>
    </div>
  {/if}
</fieldset>

<fieldset>
  <legend>{t("settings.startup")}</legend>
  <div class="check">
    <input
      id="restoreWindow"
      type="checkbox"
      aria-describedby="restoreWindow-note"
      checked={value.restoreWindow}
      onchange={(e) => onchange({ ...value, restoreWindow: e.currentTarget.checked })}
    />
    <div>
      <label for="restoreWindow">{t("settings.restoreWindow")}</label>
      <p id="restoreWindow-note">{t("settings.restoreWindow.note")}</p>
    </div>
  </div>
</fieldset>

<style>
  fieldset {
    margin: 0;
    padding: 10px 14px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
  }
  legend {
    padding: 0 4px;
    font-weight: 600;
  }
  /* macOS puts the heading above the box, Classic on its border. */
  :global([data-style="macos"]) legend {
    float: left;
    width: 100%;
    padding: 0 0 4px;
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
  }
  select {
    width: 230px;
    height: var(--control-height);
    padding: 0 8px;
    border: 1px solid var(--line);
    border-radius: min(var(--radius-control), 8px);
    background: var(--field);
  }
  .icons {
    flex: none;
    width: 230px;
    display: flex;
    justify-content: space-between;
  }
  .icons label {
    display: flex;
    flex-direction: column;
    align-items: center;
  }
  .icons img {
    width: 60px;
    height: 60px;
  }
  .icons input {
    margin: 0;
    vertical-align: -1px;
  }
  .check {
    display: flex;
    align-items: flex-start;
    gap: 9px;
  }
  input {
    margin: 3px 0 0;
    accent-color: var(--accent);
  }
  p {
    color: var(--muted);
  }
</style>
