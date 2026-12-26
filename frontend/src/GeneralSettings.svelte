<script lang="ts">
  import { System } from "@wailsio/runtime";
  import { Icon, Language, Style, Theme, type Settings } from "../bindings/github.com/aluedtke7/cloudCommander/internal/settings";
  import flat from "./icons/flat.png";
  import glass from "./icons/glass.png";
  import neon from "./icons/neon.png";
  import Check from "./lib/Check.svelte";
  import Group from "./lib/Group.svelte";
  import type { Key } from "./lib/i18n";
  import { preferences, t } from "./lib/preferences.svelte";
  import Row from "./lib/Row.svelte";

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
  <Row label={t(`settings.${id}`)} for={id}>
    <select {id} class="control" value={value[id]} onchange={(e) => onchange({ ...value, [id]: e.currentTarget.value })}>
      {#each options as [option, label] (option)}
        <option value={option}>{label}</option>
      {/each}
    </select>
  </Row>
{/snippet}

<Group title={t("settings.appearance")}>
  {@render choice("language", languages)}
  {@render choice("style", styles)}
  {@render choice("theme", themes)}
  <!-- On Linux the icon comes from the .desktop file, a running app cannot change it. -->
  {#if !System.IsLinux()}
    <Row
      label={t("settings.icon")}
      note={t(System.IsMac() ? "settings.icon.note.mac" : "settings.icon.note")}
      labelId="icon-label"
      noteId="icon-note"
    >
      <div class="icons" role="radiogroup" aria-labelledby="icon-label" aria-describedby="icon-note">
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
    </Row>
  {/if}
</Group>

<Group title={t("settings.startup")}>
  <Check
    id="restoreWindow"
    label={t("settings.restoreWindow")}
    note={t("settings.restoreWindow.note")}
    checked={value.restoreWindow}
    onchange={(restoreWindow) => onchange({ ...value, restoreWindow })}
  />
  <Check
    id="renewSignIns"
    label={t("settings.renewSignIns")}
    note={t("settings.renewSignIns.note")}
    checked={value.renewSignIns}
    onchange={(renewSignIns) => onchange({ ...value, renewSignIns })}
  />
</Group>

<style>
  select {
    width: 230px;
  }
  .icons {
    flex: none;
    width: 230px;
    display: flex;
    justify-content: space-between;
  }
  .icons label {
    position: relative;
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
  input {
    accent-color: var(--accent);
  }
  /* macOS marks a picture with a frame, not with a button next to it. */
  :global([data-style="macos"]) .icons {
    gap: 14px;
    width: auto;
  }
  :global([data-style="macos"]) .icons img {
    width: 52px;
    height: 52px;
    padding: 3px;
    border: 2.5px solid transparent;
    border-radius: 16px;
  }
  :global([data-style="macos"]) .icons label:has(:checked) {
    font-weight: 600;
  }
  :global([data-style="macos"]) .icons label:has(:checked) img {
    border-color: var(--accent);
  }
  :global([data-style="macos"]) .icons label:has(:focus-visible) img {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  :global([data-style="macos"]) .icons input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
</style>
