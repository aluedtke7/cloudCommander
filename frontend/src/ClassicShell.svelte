<script lang="ts">
  import { System } from "@wailsio/runtime";
  import type { Snippet } from "svelte";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";

  let { children }: { children: Snippet } = $props();
</script>

<div class="shell">
  {#if System.IsMac()}
    <!-- Windows and Linux draw a title bar, on macOS the page covers it. -->
    <div class="titlebar">cloudCommander</div>
  {/if}
  <div class="toolbar" role="toolbar" aria-label={t("shell.toolbar")}>
    <button type="button" onclick={() => Windows.OpenSettings()}><Icon name="gear" />{t("shell.settings")}</button>
  </div>
  <div class="body">
    <nav aria-label={t("shell.navigation")}>
      <h2>{t("shell.stages")}</h2>
      <p>{t("shell.noStages")}</p>
    </nav>
    <main>{@render children()}</main>
  </div>
  <footer>{t("shell.status")}</footer>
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
  }
  .toolbar button:hover {
    border-color: var(--line);
    background: var(--selected);
  }
  .body {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  nav {
    width: 264px;
    flex: none;
    box-sizing: border-box;
    padding: 8px 10px;
    border-right: 1px solid var(--line);
    background: var(--bg);
  }
  h2 {
    font-size: 12px;
    font-weight: 600;
  }
  p {
    padding: 4px 0;
    color: var(--muted);
  }
  main {
    flex: 1;
    min-width: 0;
    display: flex;
    overflow: auto;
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
