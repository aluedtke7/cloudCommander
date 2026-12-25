<script lang="ts">
  import { System } from "@wailsio/runtime";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import type { Settings } from "../bindings/github.com/aluedtke7/cloudCommander/internal/settings";
  import GeneralSettings from "./GeneralSettings.svelte";
  import UpdateSettings from "./UpdateSettings.svelte";
  import Button from "./lib/Button.svelte";
  import Icon from "./lib/Icon.svelte";
  import { preferences, t } from "./lib/preferences.svelte";

  const categories = [
    { title: "settings.general", icon: "gear", Page: GeneralSettings },
    { title: "settings.updates", icon: "download", Page: UpdateSettings },
  ] as const;
  let current = $state(0);
  const { title, Page } = $derived(categories[current]);

  const mac = $derived(preferences.view.activeStyle === "macos");
  // Classic collects changes until OK or Apply, macOS saves each one at once.
  let draft = $state.raw<Settings>();
  let error = $state("");
  let failures = $state(0);

  async function save(settings: Settings): Promise<boolean> {
    try {
      await preferences.save(settings);
      draft = undefined;
      error = "";
      return true;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
      failures++;
      return false;
    }
  }

  async function ok() {
    if (!draft || (await save(draft))) Windows.CloseSettings();
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && Windows.CloseSettings()} />

{#snippet failure()}
  {#if error}<p class="error" role="alert">{t("settings.saveFailed", { error })}</p>{/if}
{/snippet}

{#if mac}
  <div class={["mac", { native: System.IsMac() }]}>
    <nav aria-label={t("settings.categories")}>
      <div class="titlebar"></div>
      {#each categories as category, i (category.title)}
        <button type="button" aria-current={i === current && "page"} onclick={() => (current = i)}>
          <Icon name={category.icon} />{t(category.title)}
        </button>
      {/each}
    </nav>
    <main>
      <h1 class="titlebar">{t(title)}</h1>
      <!-- Re-create the form after a failed save, so it shows the stored values. -->
      {#key failures}
        <Page value={preferences.view.settings} onchange={save} />
      {/key}
      {@render failure()}
    </main>
  </div>
{:else}
  <div class="classic">
    {#if System.IsMac()}<div class="strip">{t("settings.title")}</div>{/if}
    <div class="tabs">
      {#each categories as category, i (category.title)}
        <button type="button" aria-current={i === current && "page"} onclick={() => (current = i)}>{t(category.title)}</button>
      {/each}
    </div>
    <main>
      <Page value={draft ?? preferences.view.settings} onchange={(next) => (draft = next)} />
      {@render failure()}
    </main>
    <footer>
      <Button primary onclick={ok}>{t("button.ok")}</Button>
      <Button onclick={() => Windows.CloseSettings()}>{t("button.cancel")}</Button>
      <Button disabled={!draft} onclick={() => draft && save(draft)}>{t("button.apply")}</Button>
    </footer>
  </div>
{/if}

<style>
  .error {
    padding: 9px 11px;
    border-radius: var(--radius);
    background: var(--bad-bg);
    color: var(--bad);
    user-select: text;
    -webkit-user-select: text;
  }
  main {
    display: flex;
    flex-direction: column;
    gap: 16px;
    overflow: auto;
  }

  .mac {
    height: 100%;
    display: flex;
    background: var(--panel);
  }
  .mac.native {
    background: transparent;
  }
  .mac nav {
    width: 212px;
    flex: none;
    box-sizing: border-box;
    padding: 0 10px 10px;
    border-right: 1px solid var(--line);
    background: var(--sidebar);
  }
  .mac .titlebar {
    height: 52px;
    flex: none;
    --wails-draggable: drag;
  }
  .mac nav button {
    width: 100%;
    height: 32px;
    padding: 0 10px;
    display: flex;
    align-items: center;
    gap: 9px;
    border: 0;
    border-radius: var(--radius);
    background: transparent;
  }
  .mac nav button[aria-current="page"] {
    background: var(--selected);
    font-weight: 600;
  }
  .mac main {
    flex: 1;
    min-width: 0;
    padding: 0 20px 20px;
    background: var(--content);
  }
  h1 {
    display: flex;
    align-items: center;
    font-size: 17px;
  }

  .classic {
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--panel);
  }
  .strip {
    height: 52px;
    flex: none;
    display: grid;
    place-items: center;
    border-bottom: 1px solid var(--line);
    background: var(--bg);
    --wails-draggable: drag;
  }
  .tabs {
    flex: none;
    margin: 12px 12px 0;
    display: flex;
  }
  .tabs button {
    height: 28px;
    padding: 0 12px;
    margin-right: -1px;
    border: 1px solid var(--line);
    background: var(--tab-off);
  }
  .tabs button[aria-current="page"] {
    z-index: 1;
    border-bottom-color: var(--bg);
    background: var(--bg);
    font-weight: 600;
  }
  .classic main {
    flex: 1;
    margin: -1px 12px 0;
    padding: 14px;
    border: 1px solid var(--line);
    background: var(--bg);
  }
  footer {
    flex: none;
    padding: 12px;
    display: flex;
    justify-content: flex-end;
    gap: 6px;
  }
</style>
