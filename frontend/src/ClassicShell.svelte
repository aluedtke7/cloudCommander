<script lang="ts">
  import { System } from "@wailsio/runtime";
  import type { Snippet } from "svelte";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import StageList from "./StageList.svelte";
  import type { Key } from "./lib/i18n";
  import Icon from "./lib/Icon.svelte";
  import type { Route } from "./lib/navigation.svelte";
  import { t } from "./lib/preferences.svelte";
  import { withKeys } from "./lib/shortcuts";
  import { stages } from "./lib/stages.svelte";
  import { SidebarWidth } from "./lib/sidebarWidth.svelte";
  import { workspace } from "./lib/workspace.svelte";
  import SidebarEdge from "./SidebarEdge.svelte";
  import TabBar from "./TabBar.svelte";

  let { children, route }: { children: Snippet; route: Route | undefined } = $props();
  const sidebar = new SidebarWidth();
  const usualWidth = 264;
  const navigation = $derived(workspace.tab.pane.navigation);
  const summary = $derived(
    stages.views.map((v) => `${v.stage.name}: ${t(`signin.${v.status.state}` as Key)}`).join(" · "),
  );
</script>

<div class="shell">
  {#if System.IsMac()}
    <!-- Windows and Linux draw a title bar, on macOS the page covers it. -->
    <div class="titlebar">cloudCommander</div>
  {/if}
  <div class="toolbar" role="toolbar" aria-label={t("shell.toolbar")}>
    <button type="button" title={withKeys(t("shell.back"), "back")} disabled={!navigation.canGoBack} onclick={() => navigation.back()}>
      <Icon name="left" />{t("shell.back")}
    </button>
    <button type="button" title={withKeys(t("shell.forward"), "forward")} disabled={!navigation.canGoForward} onclick={() => navigation.forward()}>
      <Icon name="right" />{t("shell.forward")}
    </button>
    <button type="button" title={withKeys(t("menu.splitRight"), "splitRight")} disabled={workspace.tab.full} onclick={() => workspace.run("splitRight")}>
      <Icon name="split" />{t("menu.splitRight")}
    </button>
    <button type="button" title={withKeys(t("menu.splitDown"), "splitDown")} disabled={workspace.tab.full} onclick={() => workspace.run("splitDown")}>
      <Icon name="splitDown" />{t("menu.splitDown")}
    </button>
    <button type="button" disabled={workspace.tabs.length < 2} onclick={() => workspace.run("detachTab")}>
      <Icon name="window" />{t("menu.detachTab")}
    </button>
    <button type="button" onclick={() => Windows.OpenAddStage()}><Icon name="plus" />{t("stage.add")}</button>
    <button type="button" title={withKeys(t("shell.settings"), "settings")} onclick={() => Windows.OpenSettings("")}><Icon name="gear" />{t("shell.settings")}</button>
    <button type="button" class="find" onclick={() => workspace.run("search")}>
      <Icon name="search" />{withKeys(t("shell.search"), "search")}
    </button>
  </div>
  <div class="body">
    {#if workspace.sidebar}
      <nav aria-label={t("shell.navigation")} style:width="{sidebar.value ?? usualWidth}px">
        <StageList current={route} />
      </nav>
      <SidebarEdge {sidebar} usual={usualWidth} />
    {/if}
    <div class="main">
      <TabBar />
      <main>{@render children()}</main>
    </div>
  </div>
  <footer>{summary || t("shell.status")}</footer>
</div>

<style>
  .shell {
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--panel);
  }
  .titlebar {
    height: 52px;
    flex: none;
    display: grid;
    place-items: center;
    border-bottom: 1px solid var(--line);
    background: var(--bg);
    --wails-draggable: drag;
  }
  .toolbar {
    flex: none;
    padding: 4px 6px;
    display: flex;
    flex-wrap: wrap;
    border-bottom: 1px solid var(--line);
  }
  .toolbar button {
    height: 28px;
    padding: 0 9px;
    display: flex;
    align-items: center;
    gap: 7px;
    border: 1px solid transparent;
    background: transparent;
    white-space: nowrap;
  }
  .toolbar .find {
    min-width: 150px;
    margin-left: auto;
    overflow: hidden;
    border-color: var(--line);
    background: var(--field);
    color: var(--muted);
    white-space: nowrap;
  }
  .toolbar button:disabled {
    color: var(--hint);
  }
  .toolbar button:hover:not(:disabled) {
    border-color: var(--line);
    background: var(--selected);
  }
  .body {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  nav {
    max-width: 50vw; /* the window may have become smaller */
    flex: none;
    box-sizing: border-box;
    padding: 8px 6px;
    overflow: auto;
    border-right: 1px solid var(--line);
    background: var(--bg);
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  main {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
  }
  footer {
    flex: none;
    height: 24px;
    padding: 0 10px;
    display: flex;
    align-items: center;
    border-top: 1px solid var(--line);
    color: var(--muted);
  }
</style>
