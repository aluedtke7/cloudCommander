<script lang="ts">
  import ClassicShell from "./ClassicShell.svelte";
  import MacShell from "./MacShell.svelte";
  import SettingsWindow from "./SettingsWindow.svelte";
  import Welcome from "./Welcome.svelte";
  import { preferences } from "./lib/preferences.svelte";

  const isSettings = location.hash === "#settings";
  const Shell = $derived(preferences.view.activeStyle === "macos" ? MacShell : ClassicShell);
</script>

{#if isSettings}
  <SettingsWindow />
{:else}
  <Shell><Welcome /></Shell>
{/if}
