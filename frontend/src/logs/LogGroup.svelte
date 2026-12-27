<script lang="ts">
  import { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { LogProblem } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { Service, type StreamInfo, type StreamPage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/logs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import { LogLines } from "./logLines.svelte";
  import LogView from "./LogView.svelte";

  /** The streams of a log group, and the lines of one of them. */
  let { stage, group, stream }: { stage: Stage; group: string; stream: string | undefined } = $props();

  const navigation = useNavigation();
  const page = new Loader<StreamPage>();
  let streams = $state.raw<StreamInfo[]>([]);
  let search = $state("");
  const visible = $derived(streams.filter((s) => s.name.toLowerCase().includes(search.trim().toLowerCase())));
  /** A stream stays on the screen when a newer one appears in the list. */
  let latest = $state("");
  const shown = $derived(stream ?? latest);
  const fileName = $derived(`${group}_${shown}`.replace(/^\//, "").replace(/[^\w.-]+/g, "-"));

  /** Loads the latest streams, or continues the list. */
  async function load(next = "") {
    const request = Service.Streams(stage.id, group, next);
    await page.load(request, true);
    if (!page.isCurrent(request) || page.error) return;
    const found = page.value?.streams ?? [];
    streams = next ? [...streams, ...found.filter((s) => !streams.some((known) => known.name === s.name))] : found;
    latest ||= streams[0]?.name ?? "";
  }
  untrack(load);
  onDestroy(() => page.cancel());

  const findSources = (name: string) => () =>
    CancellablePromise.resolve([{ task: "", container: name, region: "", group, stream: name, problem: LogProblem.$zero }]);
</script>

<div class="view">
  <ViewHeader {stage} title={group} resource={resourceOf({ stageId: stage.id, view: "logGroup", group })}>
    {#snippet actions()}
      <Button disabled={page.loading} onclick={() => load()} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if page.error}<Problem error={page.error} retry={() => load()} />{/if}
  <div class="columns">
    <div class="panel streams">
      <div class="bar">
        <strong>{t("streams.title")}</strong>
        <input class="control search" type="search" aria-label={t("streams.search")} placeholder={t("streams.search")} bind:value={search} />
      </div>
      <div class="scroll">
        {#each visible as s (s.name)}
          <button
            type="button"
            title={s.name}
            aria-current={s.name === shown}
            onclick={() => navigation.go({ stageId: stage.id, view: "logGroup", group, stream: s.name })}
          >
            <span>{s.name}</span>
            <small class="muted" title={t("streams.last")}>
              {s.last ? dateTime(new Date(s.last), preferences.view.activeLanguage) : t("streams.empty")}
            </small>
          </button>
        {/each}
        {#if page.loading}
          <p role="status">{t("list.loading")}</p>
        {:else if page.value?.next}
          <p><Button onclick={() => load(page.value!.next)}>{t("streams.more")}</Button></p>
        {:else if !visible.length && !page.error}
          <p>{t(streams.length ? "list.noMatch" : "streams.none")}</p>
        {/if}
      </div>
    </div>
    {#if shown}
      {#key shown}
        <div class="panel lines">
          <div class="bar"><strong>Log</strong><code>{shown}</code></div>
          <LogView {stage} open={(pane) => new LogLines(stage.id, findSources(shown), () => undefined, pane)} name={fileName} />
        </div>
      {/key}
    {/if}
  </div>
</div>

<style>
  .columns {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: 10px;
  }
  .streams {
    min-width: 160px;
    flex: 0 1 270px;
  }
  .streams .search {
    min-width: 90px;
  }
  .lines {
    min-width: 0;
  }
  .lines .bar {
    white-space: normal;
  }
  code {
    min-width: 0;
    font-family: var(--mono);
    font-size: 12px;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  .scroll > button {
    width: 100%;
    padding: 7px 10px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: transparent;
    text-align: left;
  }
  .scroll > button:hover,
  .scroll > button[aria-current="true"] {
    background: var(--selected);
  }
  .scroll span {
    max-width: 100%;
    font-family: var(--mono);
    font-size: 12px;
    overflow-wrap: anywhere;
  }
</style>
