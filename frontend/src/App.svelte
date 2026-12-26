<script lang="ts" module>
  /** Tells the dialogs of the app from its main windows. */
  export const isDialog = (hash: string) => /^#(settings|addStage|update)\b/.test(hash);
</script>

<script lang="ts">
  import AddStage from "./AddStage.svelte";
  import MainWindow from "./MainWindow.svelte";
  import SettingsWindow from "./SettingsWindow.svelte";
  import UpdateWindow from "./UpdateWindow.svelte";
</script>

{#if location.hash.startsWith("#settings")}
  <SettingsWindow />
{:else if location.hash === "#addStage"}
  <AddStage />
{:else if location.hash === "#update"}
  <UpdateWindow />
{:else}
  <MainWindow />
{/if}
