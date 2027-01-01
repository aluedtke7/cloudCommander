<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { RequestKind, Service, type Kind, type Request } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, milliseconds } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { rangeKey, rangeOf } from "../lib/period";
  import PeriodChip from "../lib/PeriodChip.svelte";
  import PeriodForm from "../lib/PeriodForm.svelte";
  import Pill from "../lib/Pill.svelte";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, neighbour, RowCursor, rowKeys } from "../lib/rowKeys.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { routeKey, routeOfRequest } from "./apis";
  import { filterOf } from "./filter";
  import { RequestList } from "./requestList.svelte";
  import RequestPanel from "./RequestPanel.svelte";
  import StatusCode from "./StatusCode.svelte";

  /** The calls of an API stage, and what the function behind one of them has logged. */
  let { stage, api, kind, name, apiStage }: { stage: Stage; api: string; kind: string; name: string; apiStage: string } = $props();

  const pane = usePane();
  // The parent creates a new view for every API stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const details = new Polled(
    () => Service.Details(stage.id, kind as Kind, api, apiStage),
    () => 300_000, // everybody in the account shares the calls that AWS allows
  );
  untrack(() => {
    filter.load();
    details.refresh();
  });

  const language = $derived(preferences.view.activeLanguage);
  const apiRoute = $derived<Route>({ stageId: stage.id, view: "api", api, kind, name, apiStage });
  const log = $derived(details.value?.accessLog ?? undefined);
  /** Stays the same unless the log itself changes, so that a refresh does not begin the list anew. */
  const logKey = $derived(log?.readable ? JSON.stringify(log) : "");
  const list = $derived(logKey ? untrack(() => new RequestList(stage.id, { id: api, name, kind: kind as Kind, stage: apiStage }, log!, pane)) : undefined);

  const kinds = [RequestKind.RequestsAll, RequestKind.RequestsFailed, RequestKind.RequestsRejected, RequestKind.RequestsSlow];
  const wanted = $derived(filter.value?.requests ?? RequestKind.RequestsAll);
  const period = $derived(filter.value && rangeKey(filter.value));
  let choosing = $state(false);
  let search = $state("");
  /** What the list is about. The user may still be typing. */
  let query = $state("");
  let typing = 0;

  $effect(() => {
    const [current, requests, text] = [list, wanted, query];
    if (!current || !period) return undefined;
    untrack(() => current.reload({ kind: requests, search: text }, rangeOf(filter.value!)));
    return () => current.stop();
  });
  onDestroy(() => {
    clearTimeout(typing);
    details.stop();
    cursor.stop();
  });

  function type(text: string) {
    search = text;
    clearTimeout(typing);
    typing = window.setTimeout(() => (query = text.trim()), 500);
  }

  /** More rows at once make the window slow. */
  const batch = 500;
  let limit = $state(batch);
  const shown = $derived((list?.all ?? []).slice(0, limit));
  /** The list may begin anew while the user looks at a call. */
  let chosen = $state.raw<Request>();
  const cursor = new RowCursor();
  const marked = $derived(cursor.pending || (chosen?.id ?? ""));

  function step(direction: 1 | -1) {
    const next = neighbour(shown, shown.find((r) => r.id === marked), direction);
    if (next) cursor.moveTo(next.id, () => (chosen = next));
  }

  function choose(request: Request) {
    cursor.stop();
    chosen = chosen?.id === request.id ? undefined : request;
  }

  function refresh() {
    details.refresh();
    list?.refresh();
  }

  const example = '{"requestId":"$context.requestId","requestTimeEpoch":$context.requestTimeEpoch,"httpMethod":"$context.httpMethod","resourcePath":"$context.resourcePath","routeKey":"$context.routeKey","status":$context.status,"responseLatency":"$context.responseLatency","integrationLatency":"$context.integrationLatency","functionRequestId":"$context.integration.requestId"}';
  const time = (value: number | null) => (value === null ? "–" : milliseconds(value, language));
</script>

<div class="view">
  <ViewHeader {stage} title={name} place={apiRoute}>
    <span class="muted">{t("requests.of", { stage: apiStage })}</span>
    {#snippet actions()}
      <Button onclick={() => pane.navigation.go(apiRoute)}><Icon name="api" />{t("requests.toApi")}</Button>
      <Button disabled={details.loading || list?.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if details.value && !log}
    <p>{t("requests.off")}</p>
  {:else if details.value && !list}
    <p>{t("requests.noJson")}</p>
    <pre>{example}</pre>
  {:else if list && filter.value}
    <div class="pair">
      <div class="panel list">
        <div class="bar">
          {#each kinds.filter((k) => k !== RequestKind.RequestsSlow || log?.hasLatency || wanted === k) as k (k)}
            <Pill pressed={wanted === k} onclick={() => filter.change({ requests: k })}>{t(`requests.kind.${k as "all"}`)}</Pill>
          {/each}
          <PeriodChip range={filter.value} bind:choosing onchange={(range) => filter.change(range)} />
          <input
            class="control search"
            type="search"
            autocorrect="off"
            spellcheck="false"
            placeholder={t("requests.search")}
            aria-label={t("requests.search")}
            value={search}
            oninput={(e) => type(e.currentTarget.value)}
          />
        </div>
        <PeriodForm range={filter.value} bind:choosing onchange={(range) => filter.change(range)} />
        <div class="scroll" {@attach rowKeys(`requests|${stage.id}|${api}|${apiStage}`, step)}>
          {#if list.error}<Problem error={list.error} retry={() => list.refresh()} />{/if}
          <table>
            <thead>
              <tr>
                <th class="time">{t("requests.time")}</th>
                <th class="status">{t("executions.status")}</th>
                <th>{t("api.route")}</th>
                <th class="number">{t("executions.duration")}</th>
                <th class="number wide">{t("requests.target")}</th>
              </tr>
            </thead>
            <tbody>
              {#each shown as r (r.id)}
                <tr class={{ selected: r.id === marked }} onclick={() => choose(r)} {@attach r.id === marked && follow}>
                  <td><button type="button" aria-pressed={r.id === marked}>{dateTime(new Date(r.started), language, true)}</button></td>
                  <td><StatusCode status={r.status} /></td>
                  <td title={r.called || routeKey(r)}>{routeKey(r) || r.called || "–"}</td>
                  <td class="number">{time(r.latency)}</td>
                  <td class="number wide">{time(r.targetLatency)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
          {#if list.missing}
            <p>{t("requests.missing")}</p>
          {:else if !list.all.length && list.loading}
            <p role="status">{t("list.loading")}</p>
          {:else if !list.all.length && !list.error}
            <p>{t(list.more ? "requests.soFar" : "requests.none")}</p>
          {/if}
          {#if list.all.length > limit}
            <p><Button onclick={() => (limit += batch)}>{t("list.more")}</Button></p>
          {:else if list.more}
            <p><Button disabled={list.loading} onclick={() => ((limit += batch), list.loadMore())}>{t(wanted === RequestKind.RequestsAll && !query ? "invocations.more" : "requests.older")}</Button></p>
          {/if}
          {#if list.unreadable}<p>{t("requests.unreadable", { count: number(list.unreadable) })}</p>{/if}
        </div>
      </div>
      <div class="chosen">
        {#if chosen}
          {#key chosen.id}<RequestPanel {stage} request={chosen} target={routeOfRequest(chosen, details.value?.routes ?? [])?.target ?? undefined} hasTargetId={!!log?.hasTargetId} />{/key}
        {:else}
          <p class="muted">{t("requests.choose")}</p>
        {/if}
      </div>
    </div>
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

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
    flex: 1.1 1 0;
    min-width: 0;
  }
  .chosen {
    flex: 1 1 0;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .chosen > p {
    margin: auto;
  }
  .time {
    width: 128px;
  }
  .status {
    width: 64px;
  }
  .number {
    width: 76px;
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .panel td button {
    font-weight: inherit;
  }
  tr.selected {
    background: var(--selected);
  }
  pre {
    margin: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-family: var(--mono);
    font-size: 12px;
    user-select: text;
    -webkit-user-select: text;
  }
  /* In a narrow view, the log goes below the list. */
  @container (width < 820px) {
    .pair {
      flex-direction: column;
    }
    .chosen {
      flex-grow: 1.8;
    }
    .wide {
      display: none;
    }
  }
</style>
