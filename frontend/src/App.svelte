<script lang="ts">
  import AddStage from "./AddStage.svelte";
  import ClassicShell from "./ClassicShell.svelte";
  import MacShell from "./MacShell.svelte";
  import SettingsWindow from "./SettingsWindow.svelte";
  import StagePane from "./StagePane.svelte";
  import UpdateWindow from "./UpdateWindow.svelte";
  import Welcome from "./Welcome.svelte";
  import { preferences } from "./lib/preferences.svelte";
  import { stages } from "./lib/stages.svelte";

  const Shell = $derived(preferences.view.activeStyle === "macos" ? MacShell : ClassicShell);
  let selected = $state("");
  const view = $derived(stages.views.find((v) => v.stage.id === selected) ?? stages.views[0]);
</script>

{#if location.hash.startsWith("#settings")}
  <SettingsWindow />
{:else if location.hash === "#addStage"}
  <AddStage />
{:else if location.hash === "#update"}
  <UpdateWindow />
{:else}
  <Shell bind:selected={() => view?.stage.id ?? "", (id) => (selected = id)}>
    {#if view}{#key view.stage.id}<StagePane {view} />{/key}{:else}<Welcome />{/if}
  </Shell>
{/if}
