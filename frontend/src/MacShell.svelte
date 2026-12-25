<script lang="ts">
  import { System } from "@wailsio/runtime";
  import type { Snippet } from "svelte";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";

  let { children }: { children: Snippet } = $props();
</script>

<div class={["shell", { native: System.IsMac() }]}>
  <nav aria-label={t("shell.navigation")}>
    <div class="titlebar"></div>
    <h2>{t("shell.stages")}</h2>
    <p>{t("shell.noStages")}</p>
    <button type="button" onclick={() => Windows.OpenSettings()}><Icon name="gear" />{t("shell.settings")}</button>
  </nav>
  <div class="main">
    <header class="titlebar">cloudCommander</header>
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
  .titlebar {
    height: 52px;
    flex: none;
    --wails-draggable: drag;
  }
  h2 {
    padding: 0 10px;
    font-size: 11px;
    font-weight: 600;
    color: var(--muted);
  }
  p {
    padding: 4px 10px;
    color: var(--muted);
  }
  button {
    height: 32px;
    margin-top: auto;
    padding: 0 10px;
    display: flex;
    align-items: center;
    gap: 9px;
    border: 0;
    border-radius: var(--radius);
    background: transparent;
    text-align: left;
  }
  button:hover {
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
    padding: 0 18px;
    display: flex;
    align-items: center;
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
