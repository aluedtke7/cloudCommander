<script lang="ts">
  import { Browser, Events, System } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import { Service as Updates, type Offer } from "../bindings/github.com/aluedtke7/cloudCommander/internal/update";
  import Button from "./lib/Button.svelte";
  import type { Key } from "./lib/i18n";
  import { preferences, t } from "./lib/preferences.svelte";
  import { withKeys } from "./lib/shortcuts";

  let offer = $state.raw<Offer | null>(null);
  let phase = $state<"offer" | "downloading" | "restarting">("offer");
  let progress = $state(0);
  let error = $state("");

  const mac = $derived(preferences.view.activeStyle === "macos");
  const megabytes = $derived(
    offer &&
      (offer.size / 1e6).toLocaleString(preferences.view.activeLanguage, {
        maximumFractionDigits: offer.size < 10e6 ? 1 : 0,
      }),
  );

  Updates.Offer().then((o) => (offer = o));
  const unsubscribe = [
    Events.On("wails:updater:download-progress", ({ data }: { data: { written: number; total: number } }) => {
      progress = data.total > 0 ? data.written / data.total : 0;
    }),
    Events.On("wails:updater:update-ready", () => (phase = "restarting")),
  ];
  onDestroy(() => unsubscribe.forEach((off) => off()));

  async function install() {
    phase = "downloading";
    progress = 0;
    error = "";
    try {
      await Updates.Install();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
      phase = "offer";
    }
  }

  async function skip() {
    try {
      await Updates.Skip();
      Windows.CloseUpdate();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  }

  function download() {
    Browser.OpenURL(`https://github.com/aluedtke7/cloudCommander/releases/tag/v${offer?.version}`);
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && phase === "offer" && Windows.CloseUpdate()} />

<div class={["window", { mac, native: mac && System.IsMac() }]}>
  {#if System.IsMac()}<div class="titlebar"></div>{/if}
  {#if offer}
    <header>
      <h1>{t("update.available", { version: offer.version })}</h1>
      <p>
        {t("update.installed", { version: offer.current })}
        {#if offer.size}{t("update.size", { size: megabytes! })}{/if}
      </p>
    </header>

    <!-- svelte-ignore a11y_no_noninteractive_tabindex (lets the keyboard scroll long notes) -->
    <main tabindex="0">
      {#each offer.sections as { category, changes } (category)}
        <section class={category}>
          <h2>{t(`update.${category}` as Key)} <span>{changes?.length}</span></h2>
          <ul>
            {#each changes ?? [] as change, i (i)}<li>{change}</li>{/each}
          </ul>
        </section>
      {:else}
        <p>{t("update.noNotes")}</p>
      {/each}
    </main>

    {#if !offer.replaceable}<p class="notice">{t("update.notReplaceable")}</p>{/if}
    {#if error}<p class="notice error" role="alert">{t("update.failed", { error })}</p>{/if}

    <footer>
      {#if phase === "offer"}
        <Button onclick={skip}>{t("update.skip")}</Button>
        <div>
          <Button title={withKeys(t("update.later"), "cancel")} onclick={() => Windows.CloseUpdate()}>{t("update.later")}</Button>
          {#if offer.replaceable}
            <Button primary onclick={install}>{t(error ? "update.retry" : "update.install")}</Button>
          {:else}
            <Button primary onclick={download}>{t("update.download")}</Button>
          {/if}
        </div>
      {:else}
        <label>
          {t(phase === "downloading" ? "update.downloading" : "update.restarting")}
          <progress value={phase === "downloading" ? progress : 1}></progress>
        </label>
        <Button disabled={phase === "restarting"} onclick={() => Windows.CloseUpdate()}>{t("update.cancel")}</Button>
      {/if}
    </footer>
  {/if}
</div>

<style>
  .window {
    height: 100%;
    box-sizing: border-box;
    padding: 14px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    background: var(--panel);
  }
  .mac {
    padding: 0 24px 24px;
  }
  .native {
    background: var(--content);
  }
  .titlebar {
    height: calc(40px * var(--at-least-actual-size));
    margin-bottom: -12px;
    flex: none;
    --wails-draggable: drag;
  }
  h1 {
    font-size: var(--title-size);
  }
  p {
    color: var(--muted);
  }
  main {
    flex: 1;
    min-height: 0;
    padding: 14px 16px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    overflow: auto;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
    user-select: text;
    -webkit-user-select: text;
  }
  h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--accent);
  }
  h2 span {
    padding: 0 7px;
    border-radius: var(--radius-control);
    background: var(--selected);
    font-size: 11px;
  }
  .improved h2 {
    color: var(--improved);
  }
  .improved h2 span {
    background: var(--improved-bg);
  }
  .fixed h2 {
    color: var(--ok);
  }
  .fixed h2 span {
    background: var(--ok-bg);
  }
  .docs h2 {
    color: var(--muted);
  }
  .docs h2 span {
    background: var(--panel);
  }
  ul {
    margin: 6px 0 0;
    padding-left: 18px;
    line-height: 1.6;
    overflow-wrap: anywhere;
  }
  .notice {
    flex: none;
    padding: 9px 11px;
    border-radius: var(--radius);
    background: var(--selected);
    color: var(--text);
  }
  .error {
    max-height: 72px;
    overflow: auto;
    background: var(--bad-bg);
    color: var(--bad);
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  footer {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
  }
  footer div {
    display: flex;
    gap: 6px;
  }
  label {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 12px;
    white-space: nowrap;
  }
  progress {
    flex: 1;
    accent-color: var(--accent);
  }
</style>
