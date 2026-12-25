<script lang="ts">
  import ClassicShell from "./ClassicShell.svelte";
  import MacShell from "./MacShell.svelte";
  import SettingsWindow from "./SettingsWindow.svelte";
  import UpdateWindow from "./UpdateWindow.svelte";
  import Welcome from "./Welcome.svelte";
  import { preferences } from "./lib/preferences.svelte";

  const Shell = $derived(preferences.view.activeStyle === "macos" ? MacShell : ClassicShell);
</script>

{#if location.hash === "#settings"}
  <SettingsWindow />
{:else if location.hash === "#update"}
  <UpdateWindow />
{:else}
  <Shell><Welcome /></Shell>
{/if}
