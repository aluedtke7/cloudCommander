<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, Trait, type Function, type Numbers } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
  import { Service as StepFunctions } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { BesideList } from "../lib/besideList.svelte";
  import { milliseconds } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import Pill from "../lib/Pill.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import Sparkline from "../lib/Sparkline.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { filterOf } from "./filter.svelte";
  import { callersOf, callerText, hasTrait, matches, needsNumbers, runtimeName, share, triggerText } from "./functions";
  import PeriodChip from "./PeriodChip.svelte";
  import { Usages } from "./usages.svelte";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** AWS charges for every number, so they are not read as often as elsewhere. */
  const pause = 300_000;

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  // svelte-ignore state_referenced_locally
  const usages = new Usages(stage.id);
  const functions = new Polled(() => Service.Functions(stage.id), () => pause);
  const measured = new Polled(
    () => {
      const hours = filter.value!.hours;
      return Service.Numbers(stage.id, names, hours).then((numbers) => ({ hours, numbers: numbers ?? {} }));
    },
    () => pause,
  );
  const callers = new Polled(() => StepFunctions.Callers(stage.id), () => pause);
  untrack(() => {
    callers.refresh();
    filter.load();
    functions.refresh();
  });
  onDestroy(() => {
    functions.stop();
    measured.stop();
    callers.stop();
    usages.stop();
    beside.stop();
    observer?.disconnect();
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(functions.value ?? []);
  const names = $derived(all.map((f) => f.name));
  const nameList = $derived(names.join("\n"));
  /** The numbers of another period would be misleading. */
  const known = $derived(!!measured.value && measured.value.hours === filter.value?.hours);
  const numbers = $derived<Record<string, Numbers | undefined>>(known ? measured.value!.numbers : {});
  const visible = $derived(filter.value ? all.filter((f) => matches(f, filter.value!, numbers[f.name], sourcesOf(f))) : []);
  /** What invokes a function, as far as it is known. */
  const sourcesOf = (f: Function) => [
    ...callersOf(f, callers.value?.callers ?? []).map(callerText),
    ...(usages.of(f)?.triggers ?? []).map(triggerText),
  ];
  const runtimes = $derived([...new Set(all.map(runtimeName))].sort((a, b) => a.localeCompare(b)));
  const traits = $derived(
    [Trait.TraitErrors, Trait.TraitThrottled, Trait.TraitOutdated]
      .map((trait) => ({ trait, count: all.filter((f) => hasTrait(f, trait, numbers[f.name])).length }))
      .filter(({ trait, count }) => count || filter.value?.traits?.includes(trait)),
  );
  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "function" ? route.function : "";
  });

  $effect(() => {
    if (!nameList || !filter.value?.hours) return;
    untrack(() => measured.refresh());
  });

  function refresh() {
    functions.refresh();
    if (names.length) measured.refresh();
    usages.refresh();
    callers.refresh();
  }

  function toggle(trait: Trait) {
    const old = filter.value!.traits ?? [];
    filter.change({ traits: old.includes(trait) ? old.filter((other) => other !== trait) : [...old, trait] });
  }

  const routeOf = (f: Function): Route => ({ stageId: stage.id, view: "function", function: f.arn });

  const beside = new BesideList(pane, () => shown, () => visible, (f) => f.arn, routeOf);

  let scroll = $state<HTMLElement>();
  let observer: IntersectionObserver | undefined;
  const rows = new WeakMap<Element, Function>();
  /** Asks for the triggers and the memory of a row while it is visible. */
  const observed = (f: Function) => (row: HTMLElement) => {
    observer ??= new IntersectionObserver(
      (entries) => {
        for (const e of entries) usages[e.isIntersecting ? "show" : "hide"](rows.get(e.target)!);
      },
      { root: scroll, rootMargin: "120px" },
    );
    rows.set(row, f);
    observer.observe(row);
    return () => {
      observer?.unobserve(row);
      usages.hide(f);
    };
  };
</script>

<div class="view">
  <ViewHeader {stage} title="Lambda">
    {#if functions.value}<span class="muted">{t("functions.count", { count: number(all.length) })}</span>{/if}
    {#snippet actions()}
      {#if functions.updated}<span class="muted">{t("list.updated", { time: functions.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={functions.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if functions.error}<Problem error={functions.error} retry={() => functions.refresh()} />{/if}
  {#if measured.error}<Problem error={measured.error} retry={() => measured.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if functions.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.traits?.length} onclick={() => filter.change({ traits: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each traits as { trait, count } (trait)}
          <Pill pressed={!!filter.value.traits?.includes(trait)} onclick={() => toggle(trait)}>{t(`functions.trait.${trait as "errors"}`)} {number(count)}</Pill>
        {/each}
        <PeriodChip {filter} />
        <label class={["chip", { on: filter.value.runtime }]}>
          {t("function.runtime")}
          <select value={filter.value.runtime} onchange={(e) => filter.change({ runtime: e.currentTarget.value })}>
            <option value="">{t("filter.all")}</option>
            {#each runtimes as runtime (runtime)}<option value={runtime}>{runtime}</option>{/each}
            {#if filter.value.runtime && !runtimes.includes(filter.value.runtime)}<option value={filter.value.runtime}>{filter.value.runtime}</option>{/if}
          </select>
        </label>
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("functions.search")}
          aria-label={t("functions.search")}
          title={t("functions.search.note")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" bind:this={scroll} {@attach rowKeys(`functions|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th class="name">{t("clusters.name")}</th>
              <th class="runtime wide">{t("function.runtime")}</th>
              <th class="history wide">{t("functions.history")}</th>
              <th class="number calls">{t("function.calls")}</th>
              <th class="number errors">{t("function.errors")}</th>
              <th class="number wide">{t("function.throttled")}</th>
              <th class="number">{t("function.p95")}</th>
              <th class="number memory wide" title={t("functions.memory.note")}>{t("function.memory.used")}</th>
              <th title={t("functions.triggers.note")}>{t("functions.triggers")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible as f (f.arn)}
              {const n = $derived(numbers[f.name])}
              {const usage = $derived(usages.of(f))}
              {const [first, ...more] = $derived(sourcesOf(f))}
              <tr
                class={{ selected: f.arn === beside.marked }}
                onclick={() => beside.choose(f)}
                oncontextmenu={(e) => offerPlaces(e, routeOf(f))}
                {@attach observed(f)}
                {@attach f.arn === beside.marked && follow}
              >
                <td title={f.name}><button type="button" aria-pressed={f.arn === beside.marked}><Icon name="lambda" size={13} /><span>{f.name}</span></button></td>
                <td class="wide">
                  {#if f.outdated}
                    <span class="warn" title={t("function.outdated.note")}><Icon name="warning" size={13} />{runtimeName(f)}</span>
                  {:else}
                    {runtimeName(f)}
                  {/if}
                </td>
                <td class="wide">{#if n?.calls}<Sparkline values={n.callHistory ?? []} label={t("functions.history.note")} width={72} height={18} />{/if}</td>
                <td class="number">{n ? number(n.calls) : "…"}</td>
                <td class="number">
                  {#if n?.errors}
                    <span class="bad"><Icon name="cross" size={12} />{number(n.errors)} · {share(n.errors, n.calls, language)}</span>
                  {:else}
                    <span class="muted">{n ? 0 : "…"}</span>
                  {/if}
                </td>
                <td class="number wide">
                  {#if n?.throttled}
                    <span class="warn"><Icon name="warning" size={12} />{number(n.throttled)}</span>
                  {:else}
                    <span class="muted">{n ? 0 : "…"}</span>
                  {/if}
                </td>
                <td class="number">{n ? (n.p95 === null ? "–" : milliseconds(n.p95, language)) : "…"}</td>
                <td class="number wide" title={usage?.memoryError}>{usage ? (usage.memory ? number(usage.memory) : "–") : "…"} / {number(f.memory)} MB</td>
                <td title={[first, ...more, usage?.triggersError, callers.error].filter(Boolean).join("\n")}>
                  {#if first}
                    {first}{#if more.length}&nbsp;<span class="muted">+{number(more.length)}</span>{/if}
                  {:else if !usage || (!callers.value && !callers.error)}
                    <span class="muted">…</span>
                  {:else if usage.triggersError || callers.error}
                    <span class="muted">{t("service.unreadable")}</span>
                  {:else}
                    <span class="muted">–</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if all.length && !known && needsNumbers(filter.value)}
          {#if !measured.error}<p role="status">{t("list.loading")}</p>{/if}
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "functions.none")}</p>
        {/if}
      </div>
    </div>
  {:else if !functions.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  th,
  td {
    box-sizing: border-box;
  }
  .name {
    width: 16%;
  }
  .runtime {
    width: 12%;
  }
  .history {
    width: 92px;
  }
  .number {
    width: 9%;
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .calls {
    width: 7%;
  }
  .errors {
    width: 10%;
  }
  .memory {
    width: 13%;
  }
  td :global(svg) {
    vertical-align: middle;
  }
  td button {
    max-width: 100%;
  }
  td button span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  tr.selected {
    background: var(--selected);
  }
  .bad,
  .warn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-weight: 600;
  }
  .bad {
    color: var(--bad);
  }
  .warn {
    color: var(--warn);
  }
  /* Next to a function, there is only room for the most important columns. */
  @container (width < 900px) {
    .wide {
      display: none;
    }
    .name {
      width: 26%;
    }
    .number {
      width: 14%;
    }
    .calls {
      width: 12%;
    }
    .errors {
      width: 20%;
    }
  }
</style>
