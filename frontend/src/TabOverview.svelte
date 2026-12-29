<script lang="ts">
  import { onMount } from "svelte";
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";
  import { keysOf } from "./lib/shortcuts";
  import { stages } from "./lib/stages.svelte";
  import StageTag from "./lib/StageTag.svelte";
  import { findTabs, groupTabs } from "./lib/tabList";
  import { entryOf } from "./lib/tabs";
  import { workspace, type Tab } from "./lib/workspace.svelte";

  /** Lists all tabs of the window with their full titles, below the button that opens it. */
  let { anchor, onclose }: { anchor: HTMLElement; onclose: () => void } = $props();

  let dialog: HTMLDialogElement;
  let list = $state<HTMLElement>();
  let query = $state("");
  let selected = $state.raw<Tab | undefined>(workspace.tab);
  // svelte-ignore state_referenced_locally
  const { bottom, right } = anchor.getBoundingClientRect();

  onMount(() => dialog.showModal());

  const groups = $derived(
    groupTabs(
      findTabs(workspace.tabs.map(entryOf), query),
      stages.views.map((v) => v.stage),
    ),
  );
  const tabs = $derived(groups.flatMap((g) => g.entries.map((e) => e.tab)));
  const index = $derived(Math.max(0, selected ? tabs.indexOf(selected) : 0));
  const current = $derived(tabs[index]);

  function open(tab: Tab) {
    dialog.close();
    workspace.select(tab);
  }

  /** The last tab stays, as the window would close with it. */
  function close(tab: Tab) {
    selected = tabs[index + 1] ?? tabs[index - 1];
    workspace.close(tab);
    if (workspace.tabs.length === 1) onclose(); // the button goes as well, and with it the dialog before it could tell
    else dialog.querySelector("input")?.focus();
  }

  function press(e: KeyboardEvent) {
    const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (by && tabs.length) {
      e.preventDefault(); // or the caret moves as well
      selected = tabs[(index + by + tabs.length) % tabs.length];
    } else if (e.key === "Enter" && !e.isComposing && current) {
      e.preventDefault();
      open(current);
    }
  }

  $effect(() => {
    list?.querySelectorAll("[role=option]")[index]?.scrollIntoView({ block: "nearest" });
  });
</script>

<!-- Escape closes a modal dialog by itself. A click beside it hits the dialog, but none of its parts. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dialog} {onclose} aria-label={t("tabs.all")} style:top="{bottom + 6}px" style:--right="{right}px" style:--top="{bottom + 6}px" onclick={(e) => e.target === dialog && dialog.close()}>
  <div class="content">
    <label>
      <Icon name="search" size={16} />
      <!-- svelte-ignore a11y_autofocus -->
      <input
        type="text"
        role="combobox"
        aria-expanded="true"
        aria-controls="all-tabs"
        aria-activedescendant={current && `tab-${current.id}`}
        aria-label={t("tabs.find")}
        placeholder={t("tabs.find")}
        autocomplete="off"
        autocorrect="off"
        spellcheck="false"
        autofocus
        value={query}
        oninput={(e) => ((query = e.currentTarget.value), (selected = undefined))}
        onkeydown={press}
      />
    </label>
    <div class="list" bind:this={list} id="all-tabs" role="listbox" aria-label={t("tabs.all")}>
      {#each groups as { key, stage, entries } (key)}
        <div role="group" aria-label={stage?.name ?? t(`tabs.${key as "several"}`)}>
          <h2>{#if stage}<StageTag {stage} brief />{:else}{t(`tabs.${key as "several"}`)}{/if}</h2>
          {#each entries as { tab, title, icon, note, stages } (tab.id)}
            <!-- The input handles the keys. -->
            <div id="tab-{tab.id}" class={["row", { selected: tab === current }]} role="option" tabindex="-1" aria-selected={tab === current} onclick={() => open(tab)} onpointermove={(e) => (e.movementX || e.movementY) && (selected = tab)}>
              <Icon name={icon} />
              <strong {title}>{title}</strong>
              <span class="muted" title={note}>{note}</span>
              {#if stages.length > 1}{#each stages as s (s.id)}<StageTag stage={s} brief />{/each}{/if}
              {#if tab.frozen}<span class="shown" role="img" aria-label={t("tabs.frozen")} title={t("tabs.frozen.note")}><Icon name="frozen" size={13} /></span>{/if}
              {#if tab === workspace.tab}<span class="shown" title={t("tabs.shown")}><Icon name="ok" size={13} /></span>{/if}
              {#if tab === current && !tab.frozen}
                <button type="button" aria-label="{t("menu.closeTab")}: {title}" title={t("menu.closeTab")} onclick={(e) => (e.stopPropagation(), close(tab))}><Icon name="cross" size={10} /></button>
              {/if}
            </div>
          {/each}
        </div>
      {:else}
        <p class="muted" role="status">{t("search.none")}</p>
      {/each}
    </div>
    <footer>
      <span><kbd>↑</kbd> <kbd>↓</kbd> {t("search.choose")}</span>
      <span><kbd>Enter</kbd> {t("tabs.open")}</span>
      <span><kbd>{keysOf("showTabs")}</kbd> {t("tabs.all")}</span>
    </footer>
  </div>
</dialog>

<style>
  dialog {
    --width: min(430px, calc(100vw - 16px));
    width: var(--width);
    max-height: calc(100vh - var(--top) - 16px);
    margin: 0;
    /* Ends below the right edge of the button, but never leaves the window. */
    left: max(8px, calc(var(--right) - var(--width)));
    box-sizing: border-box;
    padding: 0;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
    color: var(--text);
    box-shadow: 0 16px 48px rgb(0 0 0 / 0.3);
    --wails-draggable: no-drag;
  }
  dialog[open] {
    display: flex;
  }
  dialog::backdrop {
    background: transparent;
  }
  .content {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  label {
    flex: none;
    padding: 10px 14px;
    display: flex;
    align-items: center;
    gap: 10px;
    border-bottom: 1px solid var(--line);
  }
  input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: transparent;
    font-size: 15px;
  }
  input::placeholder {
    color: var(--muted);
  }
  .list {
    flex: 1;
    min-height: 0;
    padding: 0 6px 6px;
    overflow: auto;
  }
  h2 {
    padding: 8px 10px 4px;
    color: var(--muted);
    font-size: 11px;
    font-weight: 600;
  }
  .row {
    height: 30px;
    padding: 0 6px 0 10px;
    display: flex;
    align-items: center;
    gap: 8px;
    border-radius: var(--radius);
  }
  .selected {
    background: var(--selected);
  }
  .row strong,
  .row .muted {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .row strong {
    flex: 0 1 auto;
    max-width: 60%;
    font-weight: 600;
  }
  .row .muted {
    flex: 1 1 0;
    min-width: 0;
  }
  .row > :global(.tag) {
    flex: none;
    max-width: 90px;
  }
  .shown {
    flex: none;
    color: var(--accent);
  }
  button {
    flex: none;
    width: 22px;
    height: 22px;
    padding: 0;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
  }
  button:hover {
    background: var(--bg);
  }
  p {
    padding: 14px 10px;
  }
  footer {
    flex: none;
    padding: 8px 14px;
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 4px 12px;
    border-top: 1px solid var(--line);
    color: var(--muted);
  }
  kbd {
    padding: 1px 6px;
    border: 1px solid var(--line);
    border-radius: min(var(--radius), 5px);
    background: var(--panel);
    font: inherit;
    font-size: 11px;
    white-space: nowrap;
  }
</style>
