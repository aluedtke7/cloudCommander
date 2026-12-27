<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import { Service, type Answer, type Range, type Widget } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { bytes } from "../lib/format";
  import { Loader } from "../lib/loader.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import { follow } from "../lib/rowKeys.svelte";
  import JsonDialog from "../logs/JsonDialog.svelte";
  import { autoQueries, queryId } from "./autoQueries.svelte";
  import { Entries, messageOf, type Entry } from "./entries.svelte";

  /** Shows a query for logs. AWS charges for what it scans, so it only runs when the user asks for it, once or every time the dashboard opens. */
  let { stage, dashboard, widget, range }: { stage: Stage; dashboard: string; widget: Widget; range: Range } = $props();

  /** More rows make the window slow. */
  const most = 200;
  const answer = new Loader<Answer>();
  onDestroy(() => {
    answer.cancel();
    entries.leave();
  });
  /** For which period the answer is. */
  let asked = $state.raw<Range>();
  const old = $derived(!!answer.value && asked !== range);

  const rows = $derived((answer.value?.rows ?? []).slice(0, most).map((row) => row ?? []));
  const entries = new Entries(() => rows.map((_, i) => entryOf(i)));
  function entryOf(index: number): Entry {
    const fields = answer.value?.fields ?? [];
    return { id: String(index), time: rows[index][fields.indexOf("@timestamp")] ?? "", message: messageOf(fields, rows[index]) };
  }

  function run() {
    entries.clear();
    asked = range;
    answer.load(Service.Query(stage.id, widget, range));
  }

  const id = $derived(queryId(stage.id, dashboard, widget));
  onMount(() => {
    autoQueries.reload();
    if (autoQueries.has(id)) run();
  });
</script>

<div class="query">
  <code title={widget.query}>{widget.query}</code>
  <p>
    {#if answer.loading}
      <Button onclick={() => answer.cancel()}>{t("button.cancel")}</Button>
      <span class="muted" role="status">{t("query.running")}</span>
    {:else}
      <Button onclick={run}>{t(answer.value ? "query.again" : "query.run")}</Button>
      <span class="muted">{answer.value ? t(old ? "query.old" : "query.scanned", { size: bytes(answer.value.scanned, preferences.view.activeLanguage) }) : t("query.costs")}</span>
    {/if}
    <label title={t("query.auto.note")}><input type="checkbox" checked={autoQueries.has(id)} onchange={(e) => autoQueries.set(id, e.currentTarget.checked)} />{t("query.auto")}</label>
  </p>
</div>
{#if answer.error}<p class="problem" role="alert">{answer.error}</p>{/if}
{#if answer.value}
  <div class="scroll">
    {#if answer.value.rows?.length}
      <table>
        <thead><tr>{#each answer.value.fields ?? [] as field (field)}<th>{field}</th>{/each}</tr></thead>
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
            >{#each row as cell, n (n)}<td title={cell}>{cell}</td>{/each}</tr>
          {/each}
        </tbody>
      </table>
      {#if answer.value.rows.length > most}<p>{t("query.more", { count: String(most) })}</p>{/if}
    {:else}
      <p>{t("query.nothing")}</p>
    {/if}
  </div>
{/if}
{#if entries.opened}
  <JsonDialog line={entries.opened} time={entries.opened.time} onstep={(direction) => entries.step(direction)} onclose={() => (entries.opened = undefined)} />
{/if}

<style>
  .query {
    flex: none;
    padding: 10px 14px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .query p {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
  }
  label {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  input {
    margin: 0;
    accent-color: var(--accent);
  }
  code {
    max-height: 4.5em;
    overflow: auto;
    font-family: var(--mono);
    font-size: 12px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  .problem {
    padding: 0 14px 10px;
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
