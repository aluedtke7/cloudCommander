<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind, Service, type Queue } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import Icon from "../lib/Icon.svelte";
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
  import { changes } from "./changes.svelte";
  import { filterOf } from "./filter";
  import { ageOf, deadLettersOf, isBehind, isOfKind, matches, span } from "./queues";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const queues = new Polled(
    () => Service.Queues(stage.id),
    () => changes.pause(false),
  );
  const numbers = new Polled(
    () => Service.Numbers(stage.id, all.map((q) => q.name)),
    () => 300_000, // AWS charges for every number
  );
  untrack(() => {
    filter.load();
    queues.refresh();
  });
  onDestroy(() => {
    queues.stop();
    numbers.stop();
    beside.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(queues.value?.queues ?? []);
  const names = $derived(all.map((q) => q.name).join());
  $effect(() => {
    if (names) untrack(() => numbers.refresh());
  });
  // Another view has changed one of them.
  let seen = changes.count;
  $effect(() => {
    if (changes.count === seen) return;
    seen = changes.count;
    untrack(() => queues.refresh());
  });
  const numbersOf = $derived((q: Queue) => numbers.value?.[q.name]);
  const visible = $derived(filter.value ? all.filter((q) => matches(q, filter.value!, numbersOf(q), all)) : []);
  const kinds = $derived(
    [Kind.KindBacklog, Kind.KindDeadLetters, Kind.KindFIFO, Kind.KindUnprotected]
      .map((kind) => ({ kind, count: all.filter((q) => isOfKind(q, kind, numbersOf(q), all)).length }))
      .filter(({ kind, count }) => count || filter.value?.kinds?.includes(kind)),
  );

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "queue" ? route.queue : "";
  });
  const routeOf = ({ url }: { url: string }): Route => ({ stageId: stage.id, view: "queue", queue: url });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (q) => q.url, routeOf);

  function toggle(kind: Kind) {
    const old = filter.value!.kinds ?? [];
    filter.change({ kinds: old.includes(kind) ? old.filter((other) => other !== kind) : [...old, kind] });
  }

  function refresh() {
    queues.refresh();
    if (all.length) numbers.refresh();
  }

  /** Opens something else than the row it is in. */
  function open(e: MouseEvent, route: Route) {
    e.stopPropagation();
    pane.navigation.go(route);
  }
</script>

<div class="view">
  <ViewHeader {stage} title="SQS">
    {#if queues.value}<span class="muted">{t("queues.count", { count: number(all.length) })}</span>{/if}
    {#snippet actions()}
      {#if queues.updated}<span class="muted">{t("list.updated", { time: queues.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={queues.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if queues.error}<Problem error={queues.error} retry={() => queues.refresh()} />{/if}
  {#if numbers.error}<Problem error={numbers.error} title={t("queues.numbers.failed")} retry={() => numbers.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if queues.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.kinds?.length} onclick={() => filter.change({ kinds: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each kinds as { kind, count } (kind)}
          <Pill pressed={!!filter.value.kinds?.includes(kind)} onclick={() => toggle(kind)}>{t(`queues.kind.${kind as "fifo"}`)} {number(count)}</Pill>
        {/each}
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("queues.search")}
          aria-label={t("queues.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`queues|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="number count" title={t("queue.approximate")}>{t("queue.ready")}</th>
              <th class="number flight wide" title={t("queue.approximate")}>{t("queue.inFlight")}</th>
              <th class="number count wide" title={t("queue.approximate")}>{t("queue.delayed")}</th>
              <th class="number age">{t("queues.oldest")}</th>
              <th class="history wide">{t("queues.history")}</th>
              <th class="letters wide">{t("queue.deadLetter")}</th>
              <th class="number count narrow" title={t("queue.deadLetter")}>DLQ</th>
              <th class="consumer wide" title={t("queue.consumers.note")}>{t("queue.consumers")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible.slice(0, limit) as q (q.url)}
              {const age = $derived(ageOf(q, numbersOf(q)))}
              {const letters = $derived(deadLettersOf(q, all))}
              <tr class={{ selected: q.url === beside.marked }} onclick={() => beside.choose(q)} oncontextmenu={(e) => offerPlaces(e, routeOf(q))} {@attach q.url === beside.marked && follow}>
                <td title={q.name}><button type="button" aria-pressed={q.url === beside.marked}><Icon name="queue" size={13} /><span>{q.name}</span></button></td>
                {#if q.error}
                  <td class="number" title={q.error}><span class="muted">–</span></td>
                  <td class="wide" colspan="2" title={q.error}><span class="muted">{t("service.unreadable")}</span></td>
                {:else}
                  <td class="number">{number(q.ready)}</td>
                  <td class="number wide">{number(q.inFlight)}</td>
                  <td class="number wide">{number(q.delayed)}</td>
                {/if}
                <td class="number">
                  {#if isBehind(q, numbersOf(q))}
                    <strong class="late" title={t("queues.late")}><Icon name="warning" size={12} />{span(age!, language)}</strong>
                  {:else}
                    <span class={{ muted: age === undefined }}>{age === undefined ? (numbers.loading && !numbers.value ? "…" : "–") : span(age, language)}</span>
                  {/if}
                </td>
                <td class="wide">
                  {#if numbersOf(q)?.ready?.some((n) => n !== null)}<Sparkline values={numbersOf(q)!.ready!} label={t("queues.history.of", { name: q.name })} width={96} height={22} bad={isBehind(q, numbersOf(q))} />{/if}
                </td>
                <td class="wide">
                  {#if q.deadLetter}
                    <button type="button" class="link" onclick={(e) => open(e, routeOf(q.deadLetter!))}><span>{q.deadLetter.name}</span></button>
                    {#if letters}<strong class="bad"><Icon name="cross" size={12} />{number(letters)}</strong>{:else if letters === 0}<span class="muted">{t("queues.empty")}</span>{/if}
                  {:else if q.sources?.length}
                    <span class="muted">{t("queues.deadLetterOf")}</span>
                    <button type="button" class="link" onclick={(e) => open(e, routeOf(q.sources![0]))}><span>{q.sources[0].name}</span></button>
                    {#if q.sources.length > 1}<span class="muted" title={q.sources.map((s) => s.name).join("\n")}>+{q.sources.length - 1}</span>{/if}
                  {:else}
                    <span class="muted">–</span>
                  {/if}
                </td>
                <td class="number narrow">
                  {#if letters}<strong class="bad"><Icon name="cross" size={12} />{number(letters)}</strong>{:else}<span class={{ muted: letters === undefined }}>{letters ?? "–"}</span>{/if}
                </td>
                <td class="wide">
                  {#if q.consumers?.length}
                    <button type="button" class="link" onclick={(e) => open(e, { stageId: stage.id, view: "function", function: q.consumers![0].arn })}><Icon name="lambda" size={12} /><span>{q.consumers[0].name}</span></button>
                    {#if q.consumers.length > 1}<span class="muted" title={q.consumers.map((c) => c.name).join("\n")}>+{q.consumers.length - 1}</span>{/if}
                  {:else}
                    <span class="muted" title={queues.value.consumersError || t("queue.consumers.note")}>{queues.value.consumersError ? t("service.unreadable") : "–"}</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}
          <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "queues.none")}</p>
        {/if}
      </div>
    </div>
  {:else if !queues.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .count {
    width: 76px;
  }
  .age {
    width: 104px;
  }
  .flight {
    width: 104px;
  }
  .history {
    width: 112px;
  }
  .letters {
    width: 18%;
  }
  .consumer {
    width: 13%;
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
    max-width: calc(100% - 44px);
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
  .narrow {
    display: none;
  }
  tr.selected {
    background: var(--selected);
  }
  /* Next to a queue, there is only room for the most important columns. */
  @container (width < 900px) {
    .wide {
      display: none;
    }
    .narrow {
      display: table-cell;
    }
    .count {
      width: 66px;
    }
    .age {
      width: 98px;
    }
  }
</style>
