<script lang="ts">
  import { System } from "@wailsio/runtime";
  import type { Snippet } from "svelte";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import StageList from "./StageList.svelte";
  import Icon from "./lib/Icon.svelte";
  import type { Route } from "./lib/navigation.svelte";
  import { t } from "./lib/preferences.svelte";
  import { withKeys } from "./lib/shortcuts";
  import { SidebarWidth } from "./lib/sidebarWidth.svelte";
  import { workspace } from "./lib/workspace.svelte";
  import SidebarEdge from "./SidebarEdge.svelte";
  import TabBar from "./TabBar.svelte";

  let { children, route }: { children: Snippet; route: Route | undefined } = $props();
  const sidebar = new SidebarWidth();
  const usualWidth = 232;
  const navigation = $derived(workspace.tab.pane.navigation);
  const tools = $derived([
    { command: "splitRight", icon: "split", label: withKeys(t("menu.splitRight"), "splitRight"), disabled: workspace.tab.full },
    { command: "splitDown", icon: "splitDown", label: withKeys(t("menu.splitDown"), "splitDown"), disabled: workspace.tab.full },
    { command: "detachTab", icon: "window", label: t("menu.detachTab"), disabled: workspace.tabs.length < 2 },
    { command: "search", icon: "search", label: withKeys(t("search.title"), "search") },
  ] as const);
</script>

{#snippet leading()}
  <button type="button" aria-label={t(workspace.sidebar ? "menu.hideSidebar" : "menu.showSidebar")} title={withKeys(t(workspace.sidebar ? "menu.hideSidebar" : "menu.showSidebar"), "sidebar")} onclick={() => workspace.run("sidebar")}>
    <Icon name="sidebar" size={20} />
  </button>
  <button type="button" disabled={!navigation.canGoBack} aria-label={t("shell.back")} title={withKeys(t("shell.back"), "back")} onclick={() => navigation.back()}>
    <Icon name="left" size={20} />
  </button>
  <button type="button" disabled={!navigation.canGoForward} aria-label={t("shell.forward")} title={withKeys(t("shell.forward"), "forward")} onclick={() => navigation.forward()}>
    <Icon name="right" size={20} />
  </button>
{/snippet}

<div class={["shell", { native: System.IsMac() }]}>
  {#if workspace.sidebar}
    <nav aria-label={t("shell.navigation")} style:width="{sidebar.value ?? usualWidth}px">
      <div class="titlebar leading">{@render leading()}</div>
      <div class="stages"><StageList current={route} /></div>
      <button type="button" onclick={() => Windows.OpenAddStage()}><Icon name="plus" />{t("stage.add")}</button>
      <button type="button" title={withKeys(t("shell.settings"), "settings")} onclick={() => Windows.OpenSettings("")}><Icon name="gear" />{t("shell.settings")}</button>
    </nav>
    <SidebarEdge {sidebar} usual={usualWidth} />
  {/if}
  <div class="main">
    <header class={["titlebar", { leading: !workspace.sidebar }]}>
      {#if !workspace.sidebar}{@render leading()}{/if}
      <TabBar />
      {#each tools as { command, icon, label, ...rest } (command)}
        <button type="button" {...rest} aria-label={label} title={label} onclick={() => workspace.run(command)}><Icon name={icon} /></button>
      {/each}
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
    max-width: 50vw; /* the window may have become smaller */
    flex: none;
    box-sizing: border-box;
    padding: 0 10px 10px;
    display: flex;
    flex-direction: column;
    background: var(--sidebar);
    border-right: 1px solid var(--line);
  }
  /* The frosted glass of the window shows here. */
  .native nav,
  .native header {
    background: var(--glass);
  }
  .titlebar {
    height: calc(52px * var(--at-least-actual-size));
    flex: none;
    --wails-draggable: drag;
  }
  /* Next to the buttons of the window. */
  .leading {
    padding-left: calc(92px * var(--at-least-actual-size));
    display: flex;
    align-items: center;
    gap: 2px;
  }
  header.leading {
    padding-left: calc(102px * var(--at-least-actual-size));
  }
  .stages {
    flex: 1;
    min-height: 0;
    overflow: auto;
  }
  .titlebar button {
    flex: none;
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
  .titlebar button:hover:not(:disabled) {
    background: var(--selected);
  }
  .titlebar button:disabled {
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
  }
  header {
    padding: 0 12px;
    display: flex;
    align-items: center;
    gap: 4px;
    background: var(--sidebar);
    border-bottom: 1px solid var(--line);
  }
  main {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
    background: var(--bg);
  }
</style>
