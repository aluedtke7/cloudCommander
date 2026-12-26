<script lang="ts">
  import { Events, Window } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import ClassicShell from "./ClassicShell.svelte";
  import { reportView } from "./lib/menu";
  import { preferences } from "./lib/preferences.svelte";
  import { saveTabs } from "./lib/saveTabs";
  import { titleOf } from "./lib/routes";
  import { shownRoute } from "./lib/stages.svelte";
  import { workspace } from "./lib/workspace.svelte";
  import { isLogCommand, logMenu } from "./logs/menu.svelte";
  import MacShell from "./MacShell.svelte";
  import SearchDialog from "./SearchDialog.svelte";
  import TabView from "./TabView.svelte";

  const Shell = $derived(preferences.view.activeStyle === "macos" ? MacShell : ClassicShell);
  const pane = $derived(workspace.tab.pane);
  const route = $derived(shownRoute(pane.navigation.current));

  onDestroy(
    Events.On("window:command", ({ data: command }) => {
      if (isLogCommand(command)) logMenu.current?.run(command);
      // A dialog that is open must not end up in a tab nobody sees.
      else if (!document.querySelector("dialog:modal")) workspace.run(command);
    }),
  );
  $effect(() => {
    reportView(workspace.id, {
      tabs: workspace.tabs.length,
      split: workspace.tab.split,
      sidebarHidden: !workspace.sidebar,
      back: pane.navigation.canGoBack,
      forward: pane.navigation.canGoForward,
      logs: !!logMenu.current,
      json: !!logMenu.current?.json,
    });
  });
  $effect(() => {
    saveTabs(workspace.id, JSON.stringify(workspace.saved));
  });
  // The system lists the windows by their titles.
  $effect(() => {
    Window.SetTitle([route && titleOf(route), "cloudCommander"].filter(Boolean).join(" – "));
  });
</script>

<Shell {route}>
  {#each workspace.tabs as tab (tab.id)}
    {#if tab.opened}<TabView {tab} />{/if}
  {/each}
</Shell>
{#if workspace.searching}<SearchDialog onclose={() => (workspace.searching = false)} />{/if}
