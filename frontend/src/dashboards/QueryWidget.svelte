<script lang="ts">
  import { onDestroy, type Snippet } from "svelte";
  import { Service, type Answer, type Widget } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { bytes } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import { follow } from "../lib/rowKeys.svelte";
  import JsonDialog from "../logs/JsonDialog.svelte";
  import { Entries, messageOf, type Entry } from "./entries.svelte";
  import { onceVisible } from "./visible";
  import { widestColumn } from "./widgets";

  /** Shows a query for logs in one period. AWS charges for what it scans, so it only runs once the user sees it, and when they ask for it again. */
  let { stage, widget, range, bar }: { stage: Stage; widget: Widget; range: Range; /** The title bar, with the button of the query. */ bar: Snippet<[Snippet]> } = $props();

  /** More rows make the window slow. */
  const most = 200;
  const answer = new Loader<Answer>();
  onDestroy(() => {
    answer.cancel();
    entries.leave();
  });
  let asked = $state(false);

  const rows = $derived((answer.value?.rows ?? []).slice(0, most).map((row) => row ?? []));
  const widest = $derived(widestColumn(rows));
  const entries = new Entries(() => rows.map((_, i) => entryOf(i)));
  function entryOf(index: number): Entry {
    const fields = answer.value?.fields ?? [];
    return { id: String(index), time: rows[index][fields.indexOf("@timestamp")] ?? "", message: messageOf(fields, rows[index]) };
  }

  function run() {
    entries.clear();
    asked = true;
    answer.load(Service.Query(stage.id, widget, range));
  }
</script>

{#snippet action()}
  {const label = $derived(t(answer.loading ? "button.cancel" : answer.value ? "query.again" : "query.run"))}
  {const scanned = $derived(answer.value && t("query.scanned", { size: bytes(answer.value.scanned, preferences.view.activeLanguage) }))}
  <button type="button" aria-label={label} title={[label, scanned].filter(Boolean).join("\n")} onclick={() => (answer.loading ? answer.cancel() : run())}>
    <Icon name={answer.loading ? "cross" : "refresh"} size={13} />
  </button>
{/snippet}

{@render bar(action)}
<div class="result" {@attach onceVisible(run)}>
  {#if answer.loading}
    <p class="muted" role="status">{t("query.running")}</p>
  {:else if answer.error}
    <p class="problem" role="alert">{answer.error}</p>
  {:else if asked && !answer.value}
    <p class="muted">{t("query.cancelled")}</p>
  {/if}
  {#if answer.value}
    <div class="scroll">
      {#if answer.value.rows?.length}
        <table>
          <thead><tr>{#each answer.value.fields ?? [] as field, n (field)}<th class={{ rest: n === widest }}>{field}</th>{/each}</tr></thead>
          <tbody>
            {#each rows as row, i (i)}
              <!-- The menu of the app offers the same for the keyboard. -->
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <tr
                class={{ current: String(i) === entries.marked?.id }}
                onclick={() => entries.mark(entryOf(i))}
                onmousedown={entries.rememberSelection}
                oncontextmenu={(e) => entries.prepareMenu(e, entryOf(i))}
                {@attach String(i) === entries.marked?.id && follow}
              >{#each row as cell, n (n)}<td class={{ rest: n === widest }} title={cell}>{cell}</td>{/each}</tr>
            {/each}
          </tbody>
        </table>
        {#if answer.value.rows.length > most}<p>{t("query.more", { count: String(most) })}</p>{/if}
      {:else}
        <p>{t("query.nothing")}</p>
      {/if}
    </div>
  {/if}
</div>
{#if entries.opened}
  <JsonDialog line={entries.opened} time={entries.opened.time} onstep={(direction) => entries.step(direction)} onclose={() => (entries.opened = undefined)} />
{/if}

<style>
  .result {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .result > p {
    flex: none;
    padding: 10px 14px;
  }
  button {
    width: 24px;
    height: 24px;
    flex: none;
    padding: 0;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
  }
  button:hover {
    background: var(--selected);
  }
  /* The columns are as wide as what they show, and the one with the longest texts gets the rest. */
  table {
    table-layout: auto;
  }
  th,
  td {
    max-width: 320px;
  }
  .rest {
    width: 100%;
    min-width: 200px;
    max-width: 0;
  }
  .problem {
    color: var(--bad);
    overflow-wrap: anywhere;
  }
  .current {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  td {
    user-select: text;
    -webkit-user-select: text;
  }
</style>
