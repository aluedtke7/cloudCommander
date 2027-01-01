<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind, Service, type Topic } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sns";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import Icon from "../lib/Icon.svelte";
  import { totalOf } from "../lib/history";
  import { number } from "../lib/localized";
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
  import { filterOf } from "./filter";
  import { countOf, isForeignOnly, isOfKind, matches, pendingOf, routeOfTarget, targetsOf } from "./topics";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);
  /** More targets do not fit into a row. */
  const mostTargets = 2;

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const topics = new Polled(
    () => Service.Topics(stage.id),
    () => 300_000, // everybody in the account shares the calls that AWS allows
  );
  const numbers = new Polled(
    () => Service.Numbers(stage.id, all.map((topic) => topic.name)),
    () => 300_000, // AWS charges for every number
  );
  untrack(() => {
    filter.load();
    topics.refresh();
  });
  onDestroy(() => {
    topics.stop();
    numbers.stop();
    beside.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(topics.value?.topics ?? []);
  const names = $derived(all.map((topic) => topic.name).join());
  $effect(() => {
    if (names) untrack(() => numbers.refresh());
  });
  const numbersOf = $derived((topic: Topic) => numbers.value?.[topic.name]);
  const visible = $derived(filter.value ? all.filter((topic) => matches(topic, filter.value!, numbersOf(topic))) : []);
  const kinds = $derived(
    [Kind.KindFailed, Kind.KindPending, Kind.KindUnsubscribed, Kind.KindFIFO]
      .map((kind) => ({ kind, count: all.filter((topic) => isOfKind(topic, kind, numbersOf(topic))).length }))
      .filter(({ kind, count }) => count || filter.value?.kinds?.includes(kind)),
  );

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "topic" ? route.topic : "";
  });
  const routeOf = ({ arn }: Topic): Route => ({ stageId: stage.id, view: "topic", topic: arn });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (topic) => topic.arn, routeOf);

  function toggle(kind: Kind) {
    const old = filter.value!.kinds ?? [];
    filter.change({ kinds: old.includes(kind) ? old.filter((other) => other !== kind) : [...old, kind] });
  }

  function refresh() {
    topics.refresh();
    if (all.length) numbers.refresh();
  }

  /** Opens something else than the row it is in. */
  function open(e: MouseEvent, route: Route) {
    e.stopPropagation();
    pane.navigation.go(route);
  }
</script>

<div class="view">
  <ViewHeader {stage} title="SNS">
    {#if topics.value}<span class="muted">{t("topics.count", { count: number(all.length) })}</span>{/if}
    {#snippet actions()}
      {#if topics.updated}<span class="muted">{t("list.updated", { time: topics.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={topics.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if topics.error}<Problem error={topics.error} retry={() => topics.refresh()} />{/if}
  {#if topics.value?.subscriptionsError}<Problem error={topics.value.subscriptionsError} title={t("topics.subscriptions.failed")} retry={() => topics.refresh()} />{/if}
  {#if numbers.error}<Problem error={numbers.error} title={t("queues.numbers.failed")} retry={() => numbers.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if topics.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.kinds?.length} onclick={() => filter.change({ kinds: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each kinds as { kind, count } (kind)}
          <Pill pressed={!!filter.value.kinds?.includes(kind)} onclick={() => toggle(kind)}>{t(`topics.kind.${kind as "fifo"}`)} {number(count)}</Pill>
        {/each}
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("topics.search")}
          aria-label={t("topics.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`topics|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="count">{t("topic.subscriptions")}</th>
              <th class="targets wide">{t("topics.targets")}</th>
              <th class="number sum" title={t("queues.history")}>{t("topic.published")}</th>
              <th class="history wide">{t("queues.history")}</th>
              <th class="number sum" title={t("topics.failed.note")}>{t("topic.failed")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible.slice(0, limit) as topic (topic.arn)}
              {const count = $derived(countOf(topic))}
              {const pending = $derived(pendingOf(topic))}
              {const targets = $derived(targetsOf(topic))}
              {const n = $derived(numbersOf(topic))}
              {const failed = $derived(totalOf(n?.failed))}
              <tr class={{ selected: topic.arn === beside.marked }} onclick={() => beside.choose(topic)} oncontextmenu={(e) => offerPlaces(e, routeOf(topic))} {@attach topic.arn === beside.marked && follow}>
                <td title={topic.name}><button type="button" aria-pressed={topic.arn === beside.marked}><Icon name="topic" size={13} /><span>{topic.name}</span></button></td>
                <td>
                  {count === undefined ? "–" : number(count)}
                  {#if pending}<strong class="late" title={t("topics.pending", { count: number(pending) })}><Icon name="warning" size={12} />{t("topics.pending", { count: number(pending) })}</strong>{/if}
                </td>
                <td class="wide" title={(topic.subscriptions ?? []).map((s) => s.name).join("\n")}>
                  {#each targets.named.slice(0, mostTargets) as target, i (i)}
                    {const route = $derived(routeOfTarget(target, stage))}
                    {i ? ", " : ""}{#if route}<button type="button" class="link" onclick={(e) => open(e, route)}><span>{target.name}</span></button>{:else}{target.name}{/if}
                  {/each}
                  {#if targets.named.length > mostTargets}<span class="muted">{t("topics.targets.more", { count: number(targets.named.length - mostTargets) })}</span>{/if}
                  {#if targets.emails}{targets.named.length ? ", " : ""}<span class="muted">{t("topics.emails", { count: number(targets.emails) })}</span>{/if}
                  {#if count === 0}<strong class="late"><Icon name="warning" size={12} />{t("topics.nobody")}</strong>{:else if isForeignOnly(topic, topics.value.subscriptionsError)}<span class="muted">{t("topics.foreign")}</span>{/if}
                </td>
                <td class="number">{n ? number(totalOf(n.published)) : numbers.loading ? "…" : "–"}</td>
                <td class="wide">
                  {#if totalOf(n?.published)}<Sparkline values={n!.published!} label={t("topics.history.of", { name: topic.name })} width={96} height={22} bad={failed > 0} />{/if}
                </td>
                <td class="number">
                  {#if failed}<strong class="bad"><Icon name="cross" size={12} />{number(failed)}</strong>{:else}<span class={{ muted: !n }}>{n ? 0 : numbers.loading ? "…" : "–"}</span>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}
          <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "topics.none")}</p>
        {/if}
      </div>
    </div>
  {:else if !topics.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .count {
    width: 150px;
  }
  .targets {
    width: 27%;
  }
  .sum {
    width: 116px;
  }
  .history {
    width: 112px;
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
  td .link {
    color: var(--accent);
    font-weight: 500;
  }
  .late,
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--warn);
    vertical-align: middle;
  }
  .bad {
    color: var(--bad);
  }
  td :global(svg[role="img"]) {
    display: block;
  }
  tr.selected {
    background: var(--selected);
  }
  /* Next to a topic, there is only room for the most important columns. */
  @container (width < 900px) {
    .wide {
      display: none;
    }
    .count {
      width: 124px;
    }
    .sum {
      width: 88px;
    }
  }
</style>
