<script lang="ts">
  import { System } from "@wailsio/runtime";
  import type { Snippet } from "svelte";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import StageList from "./StageList.svelte";
  import Icon from "./lib/Icon.svelte";
  import { navigation, type Route } from "./lib/navigation.svelte";
  import { t } from "./lib/preferences.svelte";

  let { children, route }: { children: Snippet; route: Route | undefined } = $props();
</script>

<div class={["shell", { native: System.IsMac() }]}>
  <nav aria-label={t("shell.navigation")}>
    <div class="titlebar"></div>
    <div class="stages"><StageList current={route} /></div>
    <button type="button" onclick={() => Windows.OpenAddStage()}><Icon name="plus" />{t("stage.add")}</button>
    <button type="button" onclick={() => Windows.OpenSettings("")}><Icon name="gear" />{t("shell.settings")}</button>
  </nav>
  <div class="main">
    <header class="titlebar">
      <button type="button" disabled={!navigation.canGoBack} aria-label={t("shell.back")} title={t("shell.back")} onclick={() => navigation.back()}>
        <Icon name="left" />
      </button>
      <button type="button" disabled={!navigation.canGoForward} aria-label={t("shell.forward")} title={t("shell.forward")} onclick={() => navigation.forward()}>
        <Icon name="right" />
      </button>
      cloudCommander
    </header>
    <main>{@render children()}</main>
  </div>
</div>

<style>
  .shell {
    height: 100%;
    display: flex;
    /* Without native glass, the page needs a surface of its own. */
    background: var(--panel);
  }
  .shell.native {
    background: transparent;
  }
  nav {
    width: 232px;
    flex: none;
    box-sizing: border-box;
    padding: 0 10px 10px;
    display: flex;
    flex-direction: column;
    background: var(--sidebar);
    border-right: 1px solid var(--line);
  }
  /* The frosted glass of the window shows here. */
  .native nav {
    background: var(--glass);
  }
  .titlebar {
    height: 52px;
    flex: none;
    --wails-draggable: drag;
  }
  .stages {
    flex: 1;
    min-height: 0;
    overflow: auto;
  }
  header button {
    width: 28px;
    height: 28px;
    padding: 0;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
    --wails-draggable: no-drag;
  }
  header button:hover:not(:disabled) {
    background: var(--selected);
  }
  header button:disabled {
    color: var(--hint);
  }
  nav > button {
    height: 32px;
    flex: none;
    padding: 0 10px;
    display: flex;
    align-items: center;
    gap: 9px;
    border: 0;
    border-radius: var(--radius);
    background: transparent;
    text-align: left;
  }
  nav > button:hover {
    background: var(--selected);
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--bg);
  }
  header {
    padding: 0 14px;
    display: flex;
    align-items: center;
    gap: 4px;
    border-bottom: 1px solid var(--line);
    font-weight: 600;
  }
  main {
    flex: 1;
    min-height: 0;
    display: flex;
    overflow: auto;
  }
</style>
