<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Choice, Service, type Numbers, type Stage as ApiStage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { milliseconds } from "../lib/format";
  import { totalOf } from "../lib/history";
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
  import { isOfChoice, keyOf, kindName, matches, stageNameOf } from "./apis";
  import { filterOf } from "./filter";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const apis = new Polled(
    () => Service.Stages(stage.id),
    () => 300_000, // everybody in the account shares the calls that AWS allows
  );
  const numbers = new Polled(
    () => {
      const asked = callable;
      return Service.Numbers(stage.id, asked.map(stageNameOf)).then((found) => new Map(asked.map((s, i) => [keyOf(s), found?.[i]])));
    },
    () => 300_000, // AWS charges for every number
  );
  untrack(() => {
    filter.load();
    apis.refresh();
  });
  onDestroy(() => {
    apis.stop();
    numbers.stop();
    beside.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(apis.value?.stages ?? []);
  const callable = $derived(all.filter((s) => s.stage));
  const names = $derived(callable.map(keyOf).join());
  $effect(() => {
    if (names) untrack(() => numbers.refresh());
  });
  const numbersOf = $derived((s: ApiStage): Numbers | undefined => numbers.value?.get(keyOf(s)));
  const visible = $derived(filter.value ? all.filter((s) => matches(s, filter.value!, numbersOf(s))) : []);
  const choices = $derived(
    [Choice.ChoiceFailed, Choice.ChoiceREST, Choice.ChoiceHTTP, Choice.ChoiceWebSocket]
      .map((choice) => ({ choice, count: all.filter((s) => isOfChoice(s, choice, numbersOf(s))).length }))
      .filter(({ choice, count }) => count || filter.value?.kinds?.includes(choice)),
  );
  const labelOf = (choice: Choice) => (choice === Choice.ChoiceFailed ? t("apis.failed") : kindName(choice.toUpperCase()));

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "api" ? keyOf({ id: route.api, stage: route.apiStage ?? "" }) : "";
  });
  const routeOf = ({ id, kind, name, stage: apiStage }: ApiStage): Route => ({ stageId: stage.id, view: "api", api: id, kind, name, apiStage });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), keyOf, routeOf);

  function toggle(choice: Choice) {
    const old = filter.value!.kinds ?? [];
    filter.change({ kinds: old.includes(choice) ? old.filter((other) => other !== choice) : [...old, choice] });
  }

  function refresh() {
    apis.refresh();
    if (callable.length) numbers.refresh();
  }
</script>

<div class="view">
  <ViewHeader {stage} title="API Gateway">
    {#if apis.value}<span class="muted">{t("apis.count", { apis: number(new Set(all.map((s) => s.id)).size), stages: number(callable.length) })}</span>{/if}
    {#snippet actions()}
      {#if apis.updated}<span class="muted">{t("list.updated", { time: apis.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={apis.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if apis.error}<Problem error={apis.error} retry={() => apis.refresh()} />{/if}
  {#if apis.value?.addressesError}<Problem error={apis.value.addressesError} title={t("apis.addresses.failed")} retry={() => apis.refresh()} />{/if}
  {#if numbers.error}<Problem error={numbers.error} title={t("queues.numbers.failed")} retry={() => numbers.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if apis.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.kinds?.length} onclick={() => filter.change({ kinds: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each choices as { choice, count } (choice)}
          <Pill pressed={!!filter.value.kinds?.includes(choice)} onclick={() => toggle(choice)}>{labelOf(choice)} {number(count)}</Pill>
        {/each}
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("apis.search")}
          aria-label={t("apis.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`apis|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="kind wide">{t("instance.type")}</th>
              <th class="stage" title={t("apis.stage.note")}>{t("apis.stage")}</th>
              <th class="address wide">{t("apis.address")}</th>
              <th class="number sum" title={t("queues.history")}>{t("apis.calls")}</th>
              <th class="history wide roomy">{t("queues.history")}</th>
              <th class="number errors wide" title={t("queues.history")}>4xx</th>
              <th class="number errors" title={t("queues.history")}>5xx</th>
              <th class="number latency" title={t("apis.p95.note")}>p95</th>
            </tr>
          </thead>
          <tbody>
            {#each visible.slice(0, limit) as s (keyOf(s))}
              {const key = $derived(keyOf(s))}
              {const n = $derived(numbersOf(s))}
              {const missing = $derived(s.stage && numbers.loading && !n ? "…" : "–")}
              {const failed = $derived(totalOf(n?.serverErrors))}
              <tr class={{ selected: key === beside.marked }} onclick={() => beside.choose(s)} oncontextmenu={(e) => offerPlaces(e, routeOf(s))} {@attach key === beside.marked && follow}>
                <td title={s.name}><button type="button" aria-pressed={key === beside.marked}><Icon name="api" size={13} /><span>{s.name}</span></button></td>
                <td class="wide">{kindName(s.kind)}</td>
                <td title={s.error || s.stage}>
                  {#if s.error}<span class="muted">{t("service.unreadable")}</span>{:else if s.stage}{s.stage}{:else}<span class="muted">{t("apis.stage.none")}</span>{/if}
                  {#if s.sharedNumbers}<span class="late" title={t("apis.shared")}><Icon name="warning" size={12} /><span class="hidden">{t("apis.shared")}</span></span>{/if}
                </td>
                <td class="wide" title={[...(s.addresses ?? []), s.url].filter(Boolean).join("\n")}>
                  {#if s.addresses?.length}{s.addresses.join(", ")}{:else if s.url}<span class="muted">{t(s.private ? "apis.address.private" : "apis.address.aws")}</span>{:else}<span class="muted">–</span>{/if}
                </td>
                <td class="number">{n ? number(totalOf(n.calls)) : missing}</td>
                <td class="wide roomy">
                  {#if totalOf(n?.calls)}<Sparkline values={n!.calls!} label={t("apis.history.of", { name: s.name })} width={96} height={22} />{/if}
                </td>
                <td class="number wide">{n ? number(totalOf(n.clientErrors)) : missing}</td>
                <td class="number">
                  {#if failed}<strong class="bad"><Icon name="cross" size={12} />{number(failed)}</strong>{:else}{n ? 0 : missing}{/if}
                </td>
                <td class="number">{n ? (n.p95 === null ? "–" : milliseconds(n.p95, language)) : missing}</td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}
          <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "apis.none")}</p>
        {/if}
      </div>
    </div>
  {:else if !apis.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .kind {
    width: 84px;
  }
  .stage {
    width: 104px;
  }
  .address {
    width: 21%;
  }
  .sum {
    width: 84px;
  }
  .history {
    width: 112px;
  }
  .errors {
    width: 68px;
  }
  .latency {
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
  /* Only for screen readers. */
  .hidden {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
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
  /* Next to an API, there is only room for the most important columns. */
  @container (width < 900px) {
    .wide {
      display: none;
    }
    .stage {
      width: 92px;
    }
    .sum {
      width: 72px;
    }
    .errors {
      width: 60px;
    }
    .latency {
      width: 76px;
    }
  }
</style>
