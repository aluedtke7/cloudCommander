<script lang="ts">
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";
  import { iconOf, titleOf } from "./lib/routes";
  import { shownRoute, stages } from "./lib/stages.svelte";
  import StageTag from "./lib/StageTag.svelte";
  import { workspace, type Tab } from "./lib/workspace.svelte";

  /** What a tab shows, with the stages of both halves. */
  function describe(tab: Tab) {
    const routes = tab.panes.flatMap((p) => shownRoute(p.navigation.current) ?? []);
    const main = shownRoute(tab.pane.navigation.current);
    const ids = new Set(routes.map((r) => r.stageId));
    return {
      title: (main && titleOf(main)) || t("shell.overview"),
      icon: main ? iconOf(main) : "key",
      stages: stages.views.map((v) => v.stage).filter((s) => ids.has(s.id)),
    } as const;
  }

  /** Go has registered the menus by these names. */
  function chooseMenu(e: MouseEvent & { currentTarget: HTMLElement }, tab: Tab) {
    workspace.menuTab = tab;
    e.currentTarget.style.setProperty("--custom-contextmenu", workspace.tabs.length > 1 ? "tab" : "only-tab");
  }

  function show(element: HTMLElement) {
    element.scrollIntoView({ block: "nearest", inline: "nearest" });
  }
</script>

<div class="bar">
  <div class="tabs" role="group" aria-label={t("shell.tabs")}>
    {#each workspace.tabs as tab (tab.id)}
      {const { title, icon, stages } = $derived(describe(tab))}
      {const current = $derived(tab === workspace.tab)}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        class={["tab", { current }]}
        {title}
        oncontextmenu={(e) => chooseMenu(e, tab)}
        onauxclick={(e) => e.button === 1 && workspace.close(tab)}
        {@attach (element) => {
          if (current) show(element);
        }}
      >
        <button type="button" class="name" aria-current={current && "page"} onclick={() => workspace.select(tab)}>
          <Icon name={icon} /><span>{title}</span>
          {#each stages as stage (stage.id)}<StageTag {stage} brief />{/each}
        </button>
        {#if workspace.tabs.length > 1}
          <button type="button" class="close" aria-label="{t("menu.closeTab")}: {title}" title={t("menu.closeTab")} onclick={() => workspace.close(tab)}>
            <Icon name="cross" size={10} />
          </button>
        {/if}
      </div>
    {/each}
  </div>
  <button type="button" class="new" aria-label={t("menu.newTab")} title={t("menu.newTab")} onclick={() => workspace.run("newTab")}>
    <Icon name="plus" />
  </button>
</div>

<style>
  .bar {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    background: var(--panel);
  }
  .tabs {
    min-width: 0;
    display: flex;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .tab {
    min-width: 170px; /* leaves room for a short title next to the stage */
    max-width: 340px;
    display: flex;
    align-items: center;
    color: var(--muted);
    --wails-draggable: no-drag;
  }
  .tab.current {
    background: var(--bg);
    color: var(--text);
    font-weight: 600;
  }
  button {
    border: 0;
    background: transparent;
  }
  .name {
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 0 4px 0 11px;
    display: flex;
    align-items: center;
    gap: 7px;
  }
  .name > span:first-of-type {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .name > :global(.tag) {
    flex: none;
  }
  .close,
  .new {
    width: 20px;
    height: 20px;
    margin-right: 6px;
    padding: 0;
    flex: none;
    display: grid;
    place-items: center;
    border-radius: var(--radius-control);
    --wails-draggable: no-drag;
  }
  .new {
    width: 26px;
    height: 26px;
    margin: 0 4px;
  }
  .close:hover,
  .new:hover {
    background: var(--selected);
  }
  :global([data-style="macos"]) .bar {
    height: 34px;
    border-radius: 999px;
  }
  :global([data-style="macos"]) .tabs {
    padding: 3px;
    gap: 2px;
    border-radius: 999px;
  }
  :global([data-style="macos"]) .tab {
    height: 28px;
    border-radius: 999px;
  }
  :global([data-style="macos"]) .tab.current {
    box-shadow: 0 0 0 0.5px var(--line), 0 1px 3px rgb(0 0 0 / 0.14);
  }
  :global([data-style="macos"]) .name {
    border-radius: 999px;
  }
  :global([data-style="classic"]) .bar {
    flex: none;
    height: 30px;
    border-bottom: 1px solid var(--line);
  }
  :global([data-style="classic"]) .tabs {
    height: 100%;
  }
  :global([data-style="classic"]) .tab {
    border-top: 2px solid transparent;
    border-right: 1px solid var(--line);
    background: var(--tab-off);
  }
  :global([data-style="classic"]) .tab.current {
    border-top-color: var(--accent);
    background: var(--bg);
  }
</style>
