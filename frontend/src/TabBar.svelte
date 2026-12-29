<script lang="ts">
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";
  import { withKeys } from "./lib/shortcuts";
  import StageTag from "./lib/StageTag.svelte";
  import { drag } from "./lib/drag.svelte";
  import { convert } from "./lib/layout";
  import { describeTab, routeOf, splitTitle } from "./lib/tabs";
  import { number } from "./lib/localized";
  import { workspace, type Tab } from "./lib/workspace.svelte";
  import TabOverview from "./TabOverview.svelte";

  let counter = $state<HTMLButtonElement>();
  /** Whether there are more tabs than fit, on either side. */
  let hidden = $state({ left: false, right: false });

  function watchEdges(bar: HTMLElement) {
    const update = () => (hidden = { left: bar.scrollLeft > 1, right: bar.scrollLeft + bar.clientWidth < bar.scrollWidth - 1 });
    const sizes = new ResizeObserver(update);
    const observe = () => {
      sizes.disconnect();
      for (const element of [bar, ...bar.children]) sizes.observe(element);
    };
    observe();
    const children = new MutationObserver(observe);
    children.observe(bar, { childList: true });
    bar.addEventListener("scroll", update);
    return () => {
      sizes.disconnect();
      children.disconnect();
      bar.removeEventListener("scroll", update);
    };
  }

  /** Go has registered the menus by these names. */
  function chooseMenu(e: MouseEvent & { currentTarget: HTMLElement }, tab: Tab) {
    workspace.menuTab = tab;
    e.currentTarget.style.setProperty("--custom-contextmenu", (workspace.tabs.length > 1 ? "tab" : "only-tab") + (tab.split ? "-split" : "") + (tab.frozen ? "-frozen" : ""));
  }

  function press(e: KeyboardEvent & { currentTarget: HTMLInputElement }) {
    if (e.isComposing) return;
    if (e.key === "Escape") workspace.renaming = undefined;
    else if (e.key === "Enter") workspace.finishRenaming(e.currentTarget.value);
  }

  function begin(input: HTMLInputElement) {
    input.focus();
    input.select();
  }

  function show(element: HTMLElement) {
    element.scrollIntoView({ block: "nearest", inline: "nearest" });
  }
</script>

<div class="bar" data-tabs>
  <div class={["tabs", hidden]} role="group" aria-label={t("shell.tabs")} {@attach watchEdges}>
    {#each workspace.tabs as tab (tab.id)}
      {const description = $derived(describeTab(tab))}
      {const { title, icon, stages, details } = $derived(description)}
      {const current = $derived(tab === workspace.tab)}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        class={["tab", { current }]}
        data-tab
        title={details}
        oncontextmenu={(e) => chooseMenu(e, tab)}
        onauxclick={(e) => e.button === 1 && workspace.close(tab)}
        onpointerdown={(e) => tab !== workspace.renaming && drag.press(() => ({ views: convert(tab.layout, routeOf), tab, description }), e)}
        {@attach (element) => {
          if (current) show(element);
        }}
      >
        {#if tab === workspace.renaming}
          <div class="name">
            <Icon name={icon} />
            <input
              class="control"
              aria-label={t("shell.tabName")}
              maxlength="80"
              placeholder={splitTitle(tab)}
              value={tab.name}
              onkeydown={press}
              onblur={(e) => tab === workspace.renaming && workspace.finishRenaming(e.currentTarget.value)}
              {@attach begin}
            />
          </div>
        {:else}
          <button type="button" class="name" aria-current={current && "page"} onclick={() => workspace.select(tab)} ondblclick={() => workspace.startRenaming(tab)}>
            <Icon name={icon} /><span>{title}</span>
            {#each stages as stage (stage.id)}<StageTag {stage} brief />{/each}
            {#if tab.frozen}<span class="frozen" role="img" aria-label={t("tabs.frozen")} title={t("tabs.frozen.note")}><Icon name="frozen" size={13} /></span>{/if}
          </button>
        {/if}
        {#if workspace.tabs.length > 1 && !tab.frozen}
          <button type="button" class="close" aria-label="{t("menu.closeTab")}: {title}" title={current ? withKeys(t("menu.closeTab"), "closeTab") : t("menu.closeTab")} onclick={() => workspace.close(tab)}>
            <Icon name="cross" size={10} />
          </button>
        {/if}
      </div>
    {/each}
  </div>
  <button type="button" class="new" aria-label={t("menu.newTab")} title={withKeys(t("menu.newTab"), "newTab")} onclick={() => workspace.run("newTab")}>
    <Icon name="plus" />
  </button>
  {#if workspace.tabs.length > 1}
    <button type="button" class="count" bind:this={counter} aria-haspopup="dialog" aria-expanded={workspace.overview} aria-label="{t("tabs.all")} ({number(workspace.tabs.length)})" title={withKeys(t("tabs.all"), "showTabs")} onclick={() => workspace.run("showTabs")}>
      {number(workspace.tabs.length)}<Icon name="down" size={11} />
    </button>
  {/if}
</div>
{#if workspace.overview && counter}<TabOverview anchor={counter} onclose={() => (workspace.overview = false)} />{/if}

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
    scroll-padding-inline: var(--fade);
    --fade: 40px;
    --left: 0px;
    --right: 0px;
    mask-image: linear-gradient(90deg, transparent, #000 var(--left), #000 calc(100% - var(--right)), transparent);
  }
  /* Tabs fade out where more of them follow. */
  .tabs.left {
    --left: var(--fade);
  }
  .tabs.right {
    --right: var(--fade);
  }
  /* As wide as its title. The bar scrolls if there is no room for all. */
  .tab {
    position: relative;
    flex: none;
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
    padding: 0 11px;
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
  .name > input {
    flex: 1;
    min-width: 0;
    height: 22px;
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
  .frozen {
    flex: none;
    display: grid;
    color: var(--accent);
  }
  /* The button to close the tab follows. */
  .tab.current > .name:not(:last-child) {
    padding-right: 4px;
  }
  /* Takes the place of the icon, so that other tabs need no room for it and stay where they are. */
  .tab:not(.current) > .close {
    position: absolute;
    left: 8px;
    margin: 0;
    background: var(--panel);
    opacity: 0;
  }
  .tab:not(.current):hover > .close,
  .tab > .close:focus-visible {
    opacity: 1;
  }
  .count {
    flex: none;
    height: 26px;
    margin-right: 4px;
    padding: 0 9px;
    display: flex;
    align-items: center;
    gap: 5px;
    border-radius: var(--radius-control);
    font-weight: 600;
    --wails-draggable: no-drag;
  }
  .count:hover,
  .count[aria-expanded="true"] {
    background: var(--selected);
  }
  .new {
    width: 26px;
    height: 26px;
    margin: 0 4px;
  }
  .tab > .close:hover,
  .new:hover {
    background: var(--selected);
  }
  :global([data-style="macos"]) .bar {
    height: 34px;
    border-radius: 999px;
    background: var(--on-glass); /* the toolbar shines through */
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
