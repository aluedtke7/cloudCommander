<script lang="ts">
  import { onMount } from "svelte";
  import { Service, type Tile, TileKind } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
  import Button from "../lib/Button.svelte";
  import { errorText } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import PeriodChip from "../lib/PeriodChip.svelte";
  import PeriodForm from "../lib/PeriodForm.svelte";
  import { t } from "../lib/preferences.svelte";
  import { signedInStages } from "../lib/stages.svelte";
  import DeleteDialog from "./DeleteDialog.svelte";
  import { ownDashboards } from "./own.svelte";
  import TileCard from "./TileCard.svelte";
  import TileInspector from "./TileInspector.svelte";
  import { iconOf, isComplete, moveTile, withKind } from "./tiles";

  /** Shows a dashboard that the user has put together, and lets them change it. */
  let { id }: { id: string } = $props();

  const saved = $derived(ownDashboards.find(id));
  /** What the user is working on. It is only saved when they are done. */
  const draft = $derived(ownDashboards.draftOf(id));
  const shown = $derived(draft ?? saved);
  const tiles = $derived(shown?.tiles ?? []);
  let selected = $state("");
  const chosen = $derived(tiles.find((tile) => tile.id === selected));
  let round = $state(0);
  let error = $state("");
  let deleting = $state(false);
  /** Whether the user is choosing a period by hand. */
  let choosing = $state(false);

  // A new one has nothing to show yet.
  onMount(() => {
    if (saved && !draft && !saved.tiles?.length) edit();
  });

  function edit() {
    ownDashboards.edit(saved!);
    selected = saved?.tiles?.[0]?.id ?? "";
  }

  /** Does something that Go may refuse. */
  async function attempt(run: () => Promise<unknown>) {
    error = "";
    try {
      await run();
    } catch (e) {
      error = errorText(e);
    }
  }
  const changeRange = (range: Range) => attempt(() => Service.SaveOwn({ ...saved!, ...range }));
  const finish = () => attempt(() => ownDashboards.finish(id));
  function cancel() {
    ownDashboards.discard(id);
    error = "";
  }

  const change = (next: Tile[]) => ownDashboards.change(id, { tiles: next });
  const replace = (tile: Tile) => change(tiles.map((other) => (other.id === tile.id ? tile : other)));
  function add() {
    const empty = { id: `new-${Date.now()}`, stages: signedInStages().map((s) => s.id), resource: null, metric: "", width: 1, widget: null } as Partial<Tile> as Tile;
    const tile = withKind(empty, TileKind.TileQueue);
    change([...tiles, tile]);
    selected = tile.id;
  }
  function remove(id: string) {
    const index = tiles.findIndex((tile) => tile.id === id);
    const next = tiles.filter((tile) => tile.id !== id);
    change(next);
    selected = next[Math.min(index, next.length - 1)]?.id ?? "";
  }

  const nameOf = (tile: Tile) => (tile.widget ? tile.widget.title || t("widget.untitled") : (tile.resource?.name ?? t(`tile.${tile.kind as "alarms"}`)));

  /** Drags a tile. It takes the place of the one under the pointer. */
  function drag(e: PointerEvent, id: string) {
    if (e.button !== 0) return;
    e.preventDefault();
    selected = id;
    const listening = new AbortController();
    const { signal } = listening;
    /** After a move, the pointer may still be over the same large tile. That must not move both back. */
    let last: string | undefined;
    window.addEventListener("pointermove", (move) => {
      const over = document.elementFromPoint(move.clientX, move.clientY)?.closest<HTMLElement>("[data-tile]")?.dataset.tile;
      if (over !== last && over && over !== id) change(moveTile(tiles, id, tiles.findIndex((tile) => tile.id === over)));
      last = over;
    }, { signal });
    for (const end of ["pointerup", "pointercancel"]) window.addEventListener(end, () => listening.abort(), { signal });
  }
  function step(e: KeyboardEvent, id: string) {
    const by = { ArrowLeft: -1, ArrowUp: -1, ArrowRight: 1, ArrowDown: 1 }[e.key];
    if (!by) return;
    e.preventDefault();
    e.stopPropagation();
    change(moveTile(tiles, id, tiles.findIndex((tile) => tile.id === id) + by));
  }
</script>

<div class="view">
  {#if !shown}
    <p role="status">{t("own.gone")}</p>
  {:else}
    <header>
      <div>
        {#if draft}
          <input class="control name" aria-label={t("own.name")} maxlength="80" value={draft.name} oninput={(e) => ownDashboards.change(id, { name: e.currentTarget.value })} />
        {:else}
          <h1>{shown.name}</h1>
          <span class="muted" title={t("own.note")}>{t("own.title")}</span>
        {/if}
      </div>
      <div>
        {#if draft}
          <Button danger onclick={() => (deleting = true)}>{t("own.delete")}</Button>
          <Button onclick={add}><Icon name="plus" />{t("tile.add")}</Button>
          <Button onclick={cancel}>{t("button.cancel")}</Button>
          <Button primary disabled={!draft.name.trim()} onclick={finish}>{t("own.done")}</Button>
        {:else}
          <PeriodChip range={shown} bind:choosing onchange={changeRange} />
          <Button onclick={edit}>{t("own.edit")}</Button>
          <Button onclick={() => round++} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
        {/if}
      </div>
    </header>
    {#if !draft}<PeriodForm range={shown} bind:choosing onchange={changeRange} />{/if}
    {#if error}<p class="problem" role="alert">{error}</p>{/if}
    <div class={["content", { editing: draft }]}>
      <div class="grid">
        {#each tiles as tile (tile.id)}
          <div class={["place", tile.view, { selected: draft && tile.id === selected }]} style:--width={tile.width} data-tile={tile.id}>
            {#if draft}
              <div class="tools">
                <button type="button" class="grip" aria-label={t("tile.move")} title={t("tile.move")} onpointerdown={(e) => drag(e, tile.id)} onkeydown={(e) => step(e, tile.id)}><Icon name="grip" size={14} /></button>
                <button type="button" class="choose" aria-pressed={tile.id === selected} onclick={() => (selected = tile.id)}><Icon name={iconOf(tile)} size={13} /><span>{nameOf(tile)}</span></button>
                <button type="button" aria-label={t("tile.remove")} title={t("tile.remove")} onclick={() => remove(tile.id)}><Icon name="cross" size={11} /></button>
              </div>
            {/if}
            {#if isComplete(tile)}
              <TileCard {tile} range={shown} {round} />
            {:else}
              <p class="unfinished muted">{t("tile.incomplete")}</p>
            {/if}
          </div>
        {:else}
          <p class="empty muted">{t("own.empty")}</p>
        {/each}
        {#if draft}<button type="button" class="slot" onclick={add}><Icon name="plus" />{t("tile.add")}</button>{/if}
      </div>
      {#if draft && chosen}<TileInspector tile={chosen} onchange={replace} onremove={() => remove(chosen!.id)} />{/if}
    </div>
  {/if}
</div>

{#if deleting && saved}<DeleteDialog dashboard={saved} onclose={() => (deleting = false)} />{/if}

<style>
  .view {
    container-type: inline-size;
    overflow: auto;
  }
  header,
  header > div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
  }
  header {
    flex: none;
    justify-content: space-between;
  }
  h1 {
    font-size: var(--title-size);
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .name {
    width: 260px;
    font-weight: 600;
  }
  .problem {
    color: var(--bad);
  }
  .content {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: 12px;
  }
  .editing > .grid {
    padding: 3px; /* for the outline of the chosen tile */
    overflow: auto;
  }
  /* Small tiles take one row, which grows with their stages. Charts and lists take several. Small ones fill the gaps. */
  .grid {
    flex: 1;
    min-width: 0;
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    --row: 96px;
    grid-auto-rows: min-content; /* with an upper limit, they would only grow while there is room */
    grid-auto-flow: dense;
    align-content: start;
    gap: 10px;
  }
  .place {
    grid-column: span var(--width);
    grid-row: span 3;
    contain: size; /* long lists scroll, they must not make the rows higher */
    min-width: 0;
    min-height: calc(3 * var(--row) + 20px); /* with the gaps */
    display: flex;
    flex-direction: column;
  }
  .place.number {
    grid-row: span 1;
    contain: none;
    min-height: var(--row);
  }
  /* Counts with its content, or the row would not grow. */
  .place.number > :global(.tile) {
    flex: 1 0 auto;
  }
  .editing .grid {
    --row: 128px;
  }
  .editing .place {
    border-radius: var(--radius-panel);
    background: var(--panel);
  }
  .place.selected {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  .editing .place > :global(.panel),
  .editing .place > :global(.tile) {
    pointer-events: none;
  }
  .tools {
    flex: none;
    height: 28px;
    padding: 0 4px;
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .tools button {
    height: 24px;
    min-width: 24px;
    padding: 0 4px;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    border: 0;
    background: transparent;
  }
  .tools .grip {
    color: var(--muted);
    cursor: grab;
    touch-action: none;
  }
  .tools .choose {
    flex: 1;
    min-width: 0;
    justify-content: flex-start;
    font-weight: 600;
  }
  .choose span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .unfinished {
    padding: 6px 12px;
  }
  .slot {
    min-height: var(--row);
    grid-column: span 1;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    border: 1.5px dashed var(--hint);
    border-radius: var(--radius-panel);
    background: transparent;
    color: var(--accent);
    font-weight: 600;
  }
  .empty {
    grid-column: 1 / -1;
  }
  @container (width < 900px) {
    .grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .place {
      grid-column: span min(2, var(--width));
    }
    .content.editing {
      flex-direction: column;
    }
  }
</style>
