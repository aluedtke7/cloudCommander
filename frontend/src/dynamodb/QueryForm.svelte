<script lang="ts">
  import { Operator, type Details, type Query } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
  import Button from "../lib/Button.svelte";
  import { bytes } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import Pill from "../lib/Pill.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import type { ItemSearch } from "./itemSearch.svelte";
  import { draftOf, filterOperators, indexOf, keysOf, needsValue, operatorsOf, operatorText, problemOf, queryText, searchable, shownKeys } from "./items";

  /** Asks which items of a table to read. */
  let { search, details, draft }: { search: ItemSearch; details: Details; draft: Query } = $props();

  const id = $props.id();
  const keys = $derived(keysOf(details, draft.index));
  const partitions = $derived(keys.partition?.length ?? 0);
  const sorts = $derived((keys.sort ?? []).map((key) => key.name).join(", "));
  const problem = $derived(problemOf(draft, partitions));
  const scanned = $derived(indexOf(details, draft.index) ?? details.table);
  const indexes = $derived(searchable(details));

  function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!problem) search.run(partitions);
  }

  const placeholders: Record<string, string> = { S: "", N: "123", B: "Base64" };
  const addFilter = () => draft.filters!.push({ name: "", type: "", operator: Operator.Equal, value: "", to: "" });
</script>

<form class="panel" onsubmit={submit}>
  <div class="bar">
    <Pill pressed={!draft.scan} onclick={() => (draft.scan = false)}>{t("items.query")}</Pill>
    <Pill pressed={draft.scan} onclick={() => (draft.scan = true)}>{t("items.scan")}</Pill>
    {#if search.recent.length}
      <label class="chip recent">
        {t("items.recent")}
        <select
          value=""
          onchange={(e) => {
            const query = search.recent[Number(e.currentTarget.value)];
            e.currentTarget.value = "";
            search.draft = draftOf(details, query.index, query);
          }}
        >
          <option value="" disabled hidden>{t("items.recent.choose")}</option>
          {#each search.recent as query, i (i)}<option value={String(i)}>{queryText(query)}</option>{/each}
        </select>
      </label>
    {/if}
  </div>
  <div class="fields">
    <label for="{id}-index">{t("items.in")}</label>
    <div>
      <select id="{id}-index" class="control" value={draft.index} onchange={(e) => (search.draft = draftOf(details, e.currentTarget.value, draft))}>
        <option value="">{t("items.in.table")}</option>
        {#each indexes as index (index.name)}<option value={index.name}>{t("items.in.index", { name: index.name })}</option>{/each}
      </select>
      {#if !draft.scan && sorts}
        <span class="muted">{t("items.sorted", { name: sorts })}</span>
        <label class="check"><input type="checkbox" bind:checked={draft.descending} />{t("items.descending")}</label>
      {/if}
    </div>
    {#if draft.scan}
      <span></span>
      <p class="muted">{t("items.scan.note", { count: number(scanned.items), size: bytes(scanned.size, preferences.view.activeLanguage) })}</p>
    {:else}
      {#each draft.keys!.slice(0, shownKeys(draft, partitions)) as condition, i (condition.name)}
        <label for="{id}-key-{i}">{condition.name}</label>
        <div>
          {#if i < partitions}
            <span class="operator">{operatorText(Operator.Equal)}</span>
          {:else}
            <select class="control operator" aria-label={t("items.comparison", { name: condition.name })} bind:value={condition.operator}>
              {#each operatorsOf(condition) as operator (operator)}<option value={operator}>{operatorText(operator)}</option>{/each}
            </select>
          {/if}
          <input id="{id}-key-{i}" class="control value" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" placeholder={i < partitions ? placeholders[condition.type] : t("items.optional")} bind:value={condition.value} />
          {#if condition.operator === Operator.Between}
            <span class="muted">{t("items.and")}</span>
            <input class="control value" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" aria-label={t("items.end", { name: condition.name })} bind:value={condition.to} />
          {/if}
        </div>
      {/each}
    {/if}
    {#each draft.filters! as filter, i (filter)}
      <span>{i ? t("items.filter.and") : t("items.filter")}</span>
      <div>
        <input class="control name" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" placeholder={t("items.attribute")} aria-label={t("items.attribute")} title={t("items.attribute.note")} bind:value={filter.name} />
        <select class="control operator" aria-label={t("items.comparison", { name: filter.name || t("items.attribute") })} bind:value={filter.operator}>
          {#each filterOperators as operator (operator)}<option value={operator}>{operatorText(operator)}</option>{/each}
        </select>
        {#if needsValue(filter.operator)}
          <input class="control value" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" placeholder={t("items.value")} aria-label={t("items.value")} bind:value={filter.value} />
        {/if}
        {#if filter.operator === Operator.Between}
          <span class="muted">{t("items.and")}</span>
          <input class="control value" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" aria-label={t("items.end", { name: filter.name || t("items.attribute") })} bind:value={filter.to} />
        {/if}
        <Button aria-label={t("items.filter.remove")} title={t("items.filter.remove")} onclick={() => draft.filters!.splice(i, 1)}><Icon name="cross" size={12} /></Button>
      </div>
    {/each}
    <span></span>
    <div>
      <Button onclick={addFilter}><Icon name="plus" size={12} />{t("items.filter.add")}</Button>
      <Button primary type="submit" disabled={!!problem || search.loading}>{t(draft.scan ? "items.scan.run" : "items.run")}</Button>
      {#if problem}<span class="muted">{problem}</span>{/if}
    </div>
  </div>
</form>

<style>
  form {
    flex: none;
    max-height: 55%;
  }
  .recent {
    min-width: 0;
    max-width: 100%;
    margin-left: auto;
  }
  .recent select {
    min-width: 0;
    max-width: 220px;
    text-overflow: ellipsis;
  }
  .fields {
    min-height: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: minmax(70px, max-content) 1fr;
    align-items: center;
    gap: 8px 12px;
    overflow: auto;
  }
  .fields > * {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .fields > div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .operator {
    width: 132px;
  }
  .name,
  .value {
    min-width: 90px;
    flex: 0 1 220px;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 6px;
  }
</style>
