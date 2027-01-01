<script lang="ts">
  import { Dialogs } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service, type Details } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { errorText } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { decimal, number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, neighbour, rowKeys } from "../lib/rowKeys.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import ItemDialog from "./ItemDialog.svelte";
  import ItemPanel from "./ItemPanel.svelte";
  import { attributesOf, isPartial, itemsJson, lineOf, titleOfItem, valueOf, type Attributes } from "./items";
  import { searchOf } from "./itemSearch.svelte";
  import QueryForm from "./QueryForm.svelte";

  /** Finds items of a table. */
  let { stage, name }: { stage: Stage; name: string } = $props();

  const pane = usePane();
  // The parent creates a new view for every table.
  // svelte-ignore state_referenced_locally
  const search = searchOf(pane.navigation, stage, name);
  const details = new Loader<Details>();
  const load = () => details.load(Service.Details(stage.id, name));
  untrack(load);
  onDestroy(() => details.cancel());

  const d = $derived(details.value);
  $effect(() => {
    if (d) untrack(() => search.begin(d));
  });
  const tableRoute = $derived({ stageId: stage.id, view: "table", table: name } as const);

  /** More rows at once make the window slow. */
  const batch = 500;
  let limit = $state(batch);
  const shown = $derived(search.items.slice(0, limit));

  /** How many columns fit, as long as the user has not chosen any. */
  const fitting = 5;
  // svelte-ignore state_referenced_locally
  const columnsKey = `items.columns|${stage.id}|${name}`;
  let chosenColumns = $state.raw<string[] | undefined>(savedColumns());
  const attributes = $derived(d && search.asked ? attributesOf(search.items, d, search.asked.index) : []);
  const columns = $derived(chosenColumns ? attributes.filter((a) => chosenColumns!.includes(a)) : attributes.slice(0, fitting));

  function savedColumns(): string[] | undefined {
    try {
      const saved: unknown = JSON.parse(localStorage.getItem(columnsKey) ?? "null");
      return Array.isArray(saved) ? saved.filter((name) => typeof name === "string") : undefined;
    } catch {
      return undefined;
    }
  }
  function toggleColumn(column: string) {
    // Those that the current items do not have stay chosen.
    const all = chosenColumns ?? columns;
    chosenColumns = all.includes(column) ? all.filter((c) => c !== column) : [...all, column];
    localStorage.setItem(columnsKey, JSON.stringify(chosenColumns));
  }
  function resetColumns() {
    chosenColumns = undefined;
    localStorage.removeItem(columnsKey);
  }

  const cellLength = 200;
  const cell = (item: Attributes, column: string) => lineOf(valueOf(item, column)).slice(0, cellLength);

  function step(direction: 1 | -1) {
    const index = neighbour([...shown.keys()], search.chosen, direction);
    if (index !== undefined) search.chosen = index;
  }

  const status = $derived.by(() => {
    const counts = { read: number(search.read), found: number(search.items.length), units: decimal(search.units) };
    return t(search.asked?.filters?.length ? "items.status.filtered" : "items.status", counts);
  });

  let creating = $state(false);
  /** Names an item that was just created. The list only has what was queried. */
  let created = $state("");

  async function save() {
    const path = await Dialogs.SaveFile({ Filename: `${name}.json`, CanCreateDirectories: true }).catch(() => "");
    if (!path) return;
    try {
      await Service.SaveItems(path, itemsJson(search.items));
    } catch (e) {
      await Dialogs.Error({ Title: t("items.saveFailed"), Message: errorText(e) }).catch(() => {});
    }
  }
</script>

<div class="view">
  <ViewHeader {stage} title={name} place={tableRoute}>
    <span class="muted">{t("items.title")}</span>
    {#snippet actions()}
      {#if d && stage.protection !== Protection.ProtectionReadOnly}<Button onclick={() => (creating = true)}><Icon name="plus" />{t("items.create")}</Button>{/if}
      <Button onclick={() => pane.navigation.go(tableRoute)}><Icon name="table" />{t("items.toTable")}</Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={load} />{/if}
  {#if d && search.draft}
    <QueryForm {search} details={d} draft={search.draft} />
    {#if search.savingError}<p class="muted" role="alert">{t("items.notRemembered", { error: search.savingError })}</p>{/if}
    {#if created}<p class="muted" role="status">{t("items.created", { name: created })}</p>{/if}
    <div class="pair">
      <div class="panel list">
        {#if search.asked}
          <div class="bar">
            <span class="status" role="status">{search.loading && !search.read ? t("list.loading") : status}</span>
            <details class="chip">
              <summary>{t("items.columns")} <strong>{number(columns.length)}</strong><Icon name="down" size={11} /></summary>
              <div class="menu">
                {#each attributes as attribute (attribute)}
                  <label><input type="checkbox" checked={columns.includes(attribute)} onchange={() => toggleColumn(attribute)} />{attribute}</label>
                {/each}
                <Button disabled={!chosenColumns} onclick={resetColumns}>{t("items.columns.reset")}</Button>
              </div>
            </details>
            <Button disabled={!search.items.length} title={t("items.save.note")} onclick={save}>{t("items.save")}</Button>
          </div>
        {/if}
        <div class="scroll" {@attach rowKeys(`items|${stage.id}|${name}`, step)}>
          {#if search.items.length}
            <table style:min-width="{columns.length * 110}px">
              <thead>
                <tr>{#each columns as column (column)}<th title={column}>{column}</th>{/each}</tr>
              </thead>
              <tbody>
                {#each shown as item, i (i)}
                  <tr class={{ selected: i === search.chosen }} onclick={() => (search.chosen = i)} {@attach i === search.chosen && follow}>
                    {#each columns as column, c (column)}
                      <td title={cell(item, column)}>
                        {#if c}{cell(item, column)}{:else}<button type="button" aria-pressed={i === search.chosen}>{cell(item, column) || "–"}</button>{/if}
                      </td>
                    {/each}
                  </tr>
                {/each}
              </tbody>
            </table>
          {/if}
          {#if search.error}<Problem error={search.error} retry={() => search.more()} />{/if}
          {#if !search.asked}
            <p>{t("items.begin")}</p>
          {:else if !search.items.length && !search.loading && !search.error}
            <p>{t(search.next ? "items.none.soFar" : "items.none")}</p>
          {/if}
          {#if search.items.length > limit}
            <p><Button onclick={() => (limit += batch)}>{t("list.more")}</Button></p>
          {:else if search.next && !search.error}
            <p><Button disabled={search.loading} title={t("items.more.note")} onclick={() => ((limit += batch), search.more())}>{t("items.more")}</Button></p>
          {/if}
        </div>
      </div>
      {#if search.items.length}
        <div class="chosen">
          {#if search.chosen !== undefined && search.items[search.chosen]}
            {const index = search.chosen}
            {#key index}
              <ItemPanel {stage} item={search.items[index]} details={d} partial={isPartial(d, search.asked!.index) && !search.completed.includes(index)} oncomplete={(text) => search.complete(index, text)} ondelete={() => search.remove(index)} />
            {/key}
          {:else}
            <p class="muted">{t("items.choose")}</p>
          {/if}
        </div>
      {/if}
    </div>
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>
{#if creating && d}
  <ItemDialog {stage} details={d} onchange={(text) => (created = titleOfItem(JSON.parse(text), d))} onclose={() => (creating = false)} />
{/if}

<style>
  .view {
    container-type: inline-size;
  }
  .pair {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: 10px;
  }
  .list {
    flex: 1.3 1 0;
    min-width: 0;
  }
  .chosen {
    flex: 1 1 0;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .chosen > p {
    margin: auto;
  }
  .status {
    min-width: 0;
    flex: 1 1 200px;
    color: var(--muted);
    font-size: var(--note-size);
    white-space: normal;
  }
  .menu {
    right: 0;
    left: auto;
    max-height: 300px;
    overflow: auto;
  }
  .panel td button {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  tr.selected {
    background: var(--selected);
  }
  /* In a narrow view, the item goes below the list. */
  @container (width < 820px) {
    .pair {
      flex-direction: column;
    }
  }
</style>
