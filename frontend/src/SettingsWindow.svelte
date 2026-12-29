<script lang="ts">
  import { Events, System, Window } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import type { Settings } from "../bindings/github.com/aluedtke7/cloudCommander/internal/settings";
  import { Service as SignIns } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import type { Stage } from "../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import GeneralSettings from "./GeneralSettings.svelte";
  import StageSettings from "./StageSettings.svelte";
  import UpdateSettings from "./UpdateSettings.svelte";
  import Button from "./lib/Button.svelte";
  import Icon from "./lib/Icon.svelte";
  import { preferences, t } from "./lib/preferences.svelte";
  import { withKeys } from "./lib/shortcuts";
  import { stages } from "./lib/stages.svelte";

  const categories = [
    { title: "settings.general", icon: "gear" },
    { title: "settings.stages", icon: "key" },
    { title: "settings.updates", icon: "download" },
  ] as const;
  // The address may end with the ID of a stage to show.
  const initial = decodeURIComponent(location.hash.split("/")[1] ?? "");
  let stageID = $state(initial);
  const lastCategory = "settings.category";
  let current = $state(initial ? 1 : Math.max(0, categories.findIndex((c) => c.title === localStorage.getItem(lastCategory))));
  const { title } = $derived(categories[current]);
  $effect(() => localStorage.setItem(lastCategory, title));
  const Page = $derived(title === "settings.general" ? GeneralSettings : UpdateSettings);
  onDestroy(
    Events.On("settings:showStage", ({ data }) => {
      stageID = data;
      current = 1;
    }),
  );

  const mac = $derived(preferences.view.activeStyle === "macos");
  // macOS names the window after its category.
  $effect(() => void Window.SetTitle(t(mac ? title : "settings.title")));
  // Classic collects changes until OK or Apply, macOS saves each one at once.
  let draft = $state.raw<Settings>();
  let allDrafts = $state.raw<Record<string, Stage>>({});
  // A stage may be removed while it has unsaved changes.
  const stageDrafts = $derived(
    Object.fromEntries(Object.entries(allDrafts).filter(([id]) => stages.views.some((v) => v.stage.id === id))),
  );
  const changed = $derived(!!draft || Object.keys(stageDrafts).length > 0);
  let error = $state("");
  let failures = $state(0);

  /** Saves the drafts, together with the given changes. */
  async function save(settings = draft, stage?: Stage): Promise<boolean> {
    try {
      if (settings) await preferences.save(settings);
      draft = undefined;
      for (const s of stage ? [stage] : Object.values(stageDrafts)) {
        await SignIns.Save(s);
        const { [s.id]: _, ...rest } = allDrafts;
        allDrafts = rest;
      }
      error = "";
      return true;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
      failures++;
      return false;
    }
  }

  async function ok() {
    if (await save()) Windows.CloseSettings();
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
        {#if title === "settings.stages"}
          <StageSettings drafts={{}} onchange={(stage) => save(undefined, stage)} bind:selected={stageID} />
        {:else}
          <Page value={preferences.view.settings} onchange={save} />
        {/if}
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
      {#if title === "settings.stages"}
        <StageSettings
          drafts={stageDrafts}
          onchange={(stage) => (allDrafts = { ...allDrafts, [stage.id]: stage })}
          bind:selected={stageID}
        />
      {:else}
        <Page value={draft ?? preferences.view.settings} onchange={(next) => (draft = next)} />
      {/if}
      {@render failure()}
    </main>
    <footer>
      <Button primary onclick={ok}>{t("button.ok")}</Button>
      <Button title={withKeys(t("button.cancel"), "cancel")} onclick={() => Windows.CloseSettings()}>{t("button.cancel")}</Button>
      <Button disabled={!changed} onclick={() => save()}>{t("button.apply")}</Button>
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
  /* The frosted glass of the window shows here. */
  .mac.native nav {
    background: var(--glass);
  }
  .mac .titlebar {
    height: 52px;
    flex: none;
    --wails-draggable: drag;
  }
  .mac nav button {
    width: 100%;
    height: 30px;
    padding: 0 10px;
    display: flex;
    align-items: center;
    gap: 9px;
    border: 0;
    border-radius: var(--radius);
    background: transparent;
  }
  .mac nav button :global(svg) {
    color: var(--accent);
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
    font-size: 15px;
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
