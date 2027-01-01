<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Form, Kind, Service, type Cache } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/elasticache";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { bytes } from "../lib/format";
  import { latestOf, totalOf } from "../lib/history";
  import Icon from "../lib/Icon.svelte";
  import { number, percent, precisePercent } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import Pill from "../lib/Pill.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import Sparkline from "../lib/Sparkline.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { buildText, engineText, isFull, isOfKind, matches, measuredOf, sinceText, toneOf } from "./caches";
  import { changes } from "./changes.svelte";
  import CacheStatus from "./CacheStatus.svelte";
  import { filterOf } from "./filter";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const caches = new Polled(
    () => Service.Caches(stage.id),
    (list) => (changes.settling ? 20_000 : list?.caches?.some((cache) => toneOf(cache) === "run") ? 30_000 : 300_000),
  );
  const numbers = new Polled(
    () => {
      const asked = all;
      return Service.Numbers(stage.id, asked.map(measuredOf)).then((found) => new Map(asked.map((cache, i) => [cache.arn, found?.[i]])));
    },
    () => 300_000, // AWS charges for every number
  );
  untrack(() => {
    filter.load();
    caches.refresh();
  });
  onDestroy(() => {
    caches.stop();
    numbers.stop();
    beside.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(caches.value?.caches ?? []);
  const measuredKey = $derived(all.length ? JSON.stringify(all.map(measuredOf)) : "");
  $effect(() => {
    if (measuredKey) untrack(() => numbers.refresh());
  });

  // The user has changed something in another view.
  let seen = changes.count;
  $effect(() => {
    if (changes.count === seen) return;
    seen = changes.count;
    untrack(() => caches.refresh());
  });

  const numbersOf = $derived((cache: Cache) => numbers.value?.get(cache.arn));
  const visible = $derived(filter.value ? all.filter((cache) => matches(cache, filter.value!, numbersOf(cache))) : []);
  const kinds = $derived(
    [Kind.KindFull, Kind.KindSingle, Kind.KindServerless]
      .map((kind) => ({ kind, count: all.filter((cache) => isOfKind(cache, kind, numbersOf(cache))).length }))
      .filter(({ kind, count }) => count || filter.value?.kinds?.includes(kind)),
  );
  const hints: Partial<Record<Kind, string>> = $derived({ [Kind.KindFull]: t("caches.kind.full.note"), [Kind.KindSingle]: t("caches.kind.single.note") });

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "cache" ? route.cache : "";
  });
  const routeOf = ({ arn }: Cache): Route => ({ stageId: stage.id, view: "cache", cache: arn });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (cache) => cache.arn, routeOf);

  function toggle(kind: Kind) {
    const old = filter.value!.kinds ?? [];
    filter.change({ kinds: old.includes(kind) ? old.filter((other) => other !== kind) : [...old, kind] });
  }

  function refresh() {
    caches.refresh();
    if (all.length) numbers.refresh();
  }

  const clock = (at: string) => new Date(at).toLocaleTimeString(language, { timeStyle: "short" });
</script>

<div class="view">
  <ViewHeader {stage} title="ElastiCache">
    {#if caches.value}<span class="muted">{t("caches.count", { count: number(all.length) })}</span>{/if}
    {#snippet actions()}
      {#if caches.updated}<span class="muted">{t("list.updated", { time: caches.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={caches.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if caches.error}<Problem error={caches.error} retry={() => caches.refresh()} />{/if}
  {#if caches.value?.clustersError}<Problem error={caches.value.clustersError} title={t("caches.clusters.failed")} retry={() => caches.refresh()} />{/if}
  {#if caches.value?.serverlessError}<Problem error={caches.value.serverlessError} title={t("caches.serverless.failed")} retry={() => caches.refresh()} />{/if}
  {#if numbers.error}<Problem error={numbers.error} title={t("queues.numbers.failed")} retry={() => numbers.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if caches.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.kinds?.length} onclick={() => filter.change({ kinds: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each kinds as { kind, count } (kind)}
          <Pill pressed={!!filter.value.kinds?.includes(kind)} title={hints[kind]} onclick={() => toggle(kind)}>{t(`caches.kind.${kind as "full"}`)} {number(count)}</Pill>
        {/each}
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("caches.search")}
          aria-label={t("caches.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`caches|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="engine wide">Engine</th>
              <th class="build wide">{t("caches.build")}</th>
              <th class="status wide">{t("executions.status")}</th>
              <th class="number memory" title={t("caches.memory.note")}>{t("caches.memory")}</th>
              <th class="number hits" title={t("caches.hits.note")}>{t("caches.hits")}</th>
              <th class="history wide roomy">{t("queues.history")}</th>
              <th class="number evicted" title={t("caches.evicted.note")}>{t("caches.evicted")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible.slice(0, limit) as cache (cache.arn)}
              {const n = $derived(numbersOf(cache))}
              {const missing = $derived(numbers.loading && !n ? "…" : "–")}
              {const memory = $derived(latestOf(n?.memory))}
              {const size = $derived(latestOf(n?.bytes))}
              {const isLow = $derived(memory !== undefined && isFull(n))}
              <tr class={{ selected: cache.arn === beside.marked }} onclick={() => beside.choose(cache)} oncontextmenu={(e) => offerPlaces(e, routeOf(cache))} {@attach cache.arn === beside.marked && follow}>
                <td title={cache.name}><button type="button" aria-pressed={cache.arn === beside.marked}><Icon name="memory" size={13} /><span>{cache.name}</span></button></td>
                <td class="wide" title={engineText(cache)}>{engineText(cache)}</td>
                <td class="wide">{buildText(cache)}</td>
                <td class="wide"><CacheStatus {cache} /></td>
                <td class="number">
                  {#if cache.form === Form.FormServerless}{size === undefined ? missing : bytes(size, language)}{:else}<span class={{ bad: isLow }}>{#if isLow}<Icon name="warning" size={12} />{/if}{memory === undefined ? missing : percent(memory)}</span>{/if}
                </td>
                <td class="number">{n ? precisePercent(latestOf(n.hitRate)) : missing}</td>
                <td class="wide roomy">{#if n?.hitRate?.some((v) => v !== null)}<Sparkline values={n.hitRate} label={t("caches.history.of", { name: cache.name })} width={96} height={22} />{/if}</td>
                <td class="number" title={n?.pressure ? sinceText(n.pressure, clock) : undefined}>
                  {#if n?.pressure}<strong class="bad"><Icon name="cross" size={12} />{number(Math.round(totalOf(n.evictions)))}</strong>{:else}{n ? number(Math.round(totalOf(n.evictions))) : missing}{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}
          <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "caches.none")}</p>
        {/if}
      </div>
    </div>
  {:else if !caches.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .engine {
    width: 16%;
  }
  .build {
    width: 136px;
  }
  .status {
    width: 118px;
  }
  .memory {
    width: 108px;
  }
  .hits {
    width: 92px;
  }
  .history {
    width: 112px;
  }
  .evicted {
    width: 84px;
  }
  .number {
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  td button {
    max-width: 100%;
    vertical-align: middle;
  }
  td button span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--bad);
    font-weight: 600;
    vertical-align: middle;
  }
  td :global(svg[role="img"]) {
    display: block;
  }
  tr.selected {
    background: var(--selected);
  }
  /* The names matter more than the curve. */
  @container (width < 1150px) {
    .roomy {
      display: none;
    }
  }
  /* Next to a cache, there is only room for the most important columns. */
  @container (width < 900px) {
    .wide {
      display: none;
    }
  }
</style>
