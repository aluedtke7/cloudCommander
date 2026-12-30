<script lang="ts">
  import { Events, Window } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import ClassicShell from "./ClassicShell.svelte";
  import DragPreview from "./DragPreview.svelte";
  import { contentMenu, isContentCommand } from "./lib/contentMenu.svelte";
  import ContentWindow from "./lib/ContentWindow.svelte";
  import { reportView } from "./lib/menu";
  import { isPlaceCommand } from "./lib/placeMenu";
  import { preferences } from "./lib/preferences.svelte";
  import { saveTabs } from "./lib/saveTabs";
  import { titleOf } from "./lib/routes";
  import { shownRoute } from "./lib/stages.svelte";
  import { drag } from "./lib/drag.svelte";
  import { workspace } from "./lib/workspace.svelte";
  import { isLogCommand, logMenu } from "./logs/menu.svelte";
  import MacShell from "./MacShell.svelte";
  import SearchDialog from "./SearchDialog.svelte";
  import TabView from "./TabView.svelte";

  const Shell = $derived(preferences.view.activeStyle === "macos" ? MacShell : ClassicShell);
  const pane = $derived(workspace.tab.pane);
  const route = $derived(shownRoute(pane.navigation.current));
  // Always in the same order in the document: views that move there lose their scroll position.
  const tabs = $derived(workspace.tabs.toSorted((a, b) => a.id - b.id));

  onDestroy(
    Events.On("window:command", ({ data: command }) => {
      if (isLogCommand(command)) logMenu.for(command)?.run(command);
      else if (isContentCommand(command)) {
        workspace.searching = false; // its entries offer this too
        contentMenu.run(command);
      } else {
        if (isPlaceCommand(command)) workspace.searching = false; // its entries offer these too
        // A dialog that is open must not end up in a tab nobody sees.
        else if (document.querySelector("dialog:modal")) return;
        workspace.run(command);
      }
    }),
  );
  $effect(() => {
    reportView(workspace.id, {
      tabs: workspace.tabs.length,
      split: workspace.tab.split,
      full: workspace.tab.full,
      frozen: workspace.tab.frozen,
      frozenTabs: workspace.tabs.filter((tab) => tab.frozen).length,
      sidebarHidden: !workspace.sidebar,
      back: pane.navigation.canGoBack,
      forward: pane.navigation.canGoForward,
      logs: !!logMenu.for("next"),
      json: !!logMenu.for("json")?.json,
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
  {#each tabs as tab (tab.id)}
    {#if tab.opened}<TabView {tab} />{/if}
  {/each}
</Shell>
{#if drag.item}<DragPreview {...drag.item.description} />{/if}
{#if contentMenu.opened}<ContentWindow content={contentMenu.opened} onclose={() => (contentMenu.opened = undefined)} />{/if}
{#if workspace.searching}<SearchDialog onclose={() => (workspace.searching = false)} />{/if}
