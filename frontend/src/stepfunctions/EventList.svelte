<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Detail, type Event } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { duration } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import Pill from "../lib/Pill.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { compare } from "./compare";
  import { readJson } from "./json";
  import JsonRows from "./JsonRows.svelte";

  /** The history of an execution as AWS records it. */
  let { stage, detail }: { stage: Stage; detail: Detail } = $props();

  const step = 500;
  let limit = $state(step);
  let onlyFailed = $state(false);
  let search = $state("");
  let opened = $state<number>();
  const events = new Loader<Event[] | null>();
  const content = new Loader<string>();
  onDestroy(() => {
    events.cancel();
    content.cancel();
  });

  const language = $derived(preferences.view.activeLanguage);
  const start = $derived(new Date(detail.execution.started).getTime());
  const all = $derived(events.value ?? []);
  const failed = $derived(all.filter((e) => e.failed));
  const query = $derived(search.trim().toLowerCase());
  const found = $derived(
    (onlyFailed ? failed : all).filter((e) => !query || `${e.type}\n${e.step}`.toLowerCase().includes(query)),
  );

  // A running execution brings a new detail with every refresh.
  $effect(() => {
    void detail;
    untrack(load);
  });

  function load() {
    events.load(Service.Events(stage.id, detail.execution.arn), true);
  }

  function toggle(id: number) {
    opened = opened === id ? undefined : id;
    if (opened) content.load(Service.EventDetails(stage.id, detail.execution.arn, id));
    else content.cancel();
  }

  function time(event: Event): string {
    return new Date(event.time).toLocaleTimeString(language, {
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      fractionalSecondDigits: 3,
    });
  }
</script>

<div class="filters">
  <Pill pressed={!onlyFailed} onclick={() => (onlyFailed = false)}>{t("flow.filter.all")} {number(all.length)}</Pill>
  <Pill pressed={onlyFailed} onclick={() => (onlyFailed = true)}>{t("flow.filter.failed")} {number(failed.length)}</Pill>
  {#if query}<span class="muted">{t("events.countOf", { count: number(found.length), total: number(all.length) })}</span>{/if}
  <input
    class="control search"
    type="search"
    placeholder={t("events.search")}
    aria-label={t("events.search")}
    bind:value={search}
  />
</div>
{#if events.error}<Problem error={events.error} retry={load} />{/if}
<div class="scroll">
  <table>
    <thead>
      <tr>
        <th class="id">{t("events.id")}</th>
        <th class="time">{t("events.time")}</th>
        <th class="after">{t("events.after")}</th>
        <th>{t("events.type")}</th>
        <th>{t("timeline.step")}</th>
      </tr>
    </thead>
    <tbody>
      {#each found.slice(0, limit) as e (e.id)}
        <tr class={{ open: e.id === opened }} onclick={() => toggle(e.id)}>
          <td>{e.id}</td>
          <td>{time(e)}</td>
          <td>{duration(new Date(e.time).getTime() - start, language)}</td>
          <td>
            <!-- The row does the same for the mouse. -->
            <button
              type="button"
              class={{ failed: e.failed }}
              aria-expanded={e.id === opened}
              onclick={(click) => {
                click.stopPropagation();
                toggle(e.id);
              }}
            >
              <Icon name={e.failed ? "cross" : e.id === opened ? "down" : "right"} size={11} />{e.type}
            </button>
          </td>
          <td title={e.step}>{e.step}</td>
        </tr>
        {#if e.id === opened}
          <tr class="content">
            <td colspan="5">
              {#if content.error}
                <Problem error={content.error} retry={() => content.load(Service.EventDetails(stage.id, detail.execution.arn, e.id))} />
              {:else if content.value === undefined}
                <p role="status">{t("list.loading")}</p>
              {:else if content.value}
                <JsonRows rows={compare(readJson(content.value)).rows} />
              {:else}
                <p>{t("events.nothing")}</p>
              {/if}
            </td>
          </tr>
        {/if}
      {/each}
    </tbody>
  </table>
  {#if events.loading && !events.value}
    <p role="status">{t("list.loading")}</p>
  {:else if events.value && !found.length}
    <p>{t("list.noMatch")}</p>
  {:else if found.length > limit}
    <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
  {/if}
</div>

<style>
  .filters {
    flex: none;
    padding: 7px 10px;
    display: flex;
    align-items: center;
    gap: 5px;
    border-bottom: 1px solid var(--line);
  }
  .id {
    width: 46px;
  }
  .time {
    width: 96px;
  }
  .after {
    width: 96px;
  }
  .failed {
    color: var(--bad);
  }
  tr.open td {
    background: var(--selected);
  }
  .content td {
    height: auto;
    padding: 0;
    white-space: normal;
  }
  .content p {
    padding: 10px;
    color: var(--muted);
  }
  tbody tr.content:hover {
    background: none;
  }
</style>
