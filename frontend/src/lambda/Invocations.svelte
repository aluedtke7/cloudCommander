<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { InvocationKind, type ColdStarts, type Invocation, type Numbers } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
  import type { Origin } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, executionName, milliseconds, nameOf, shortName } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import { isCustom } from "../lib/period";
  import PeriodChip from "../lib/PeriodChip.svelte";
  import PeriodForm from "../lib/PeriodForm.svelte";
  import Pill from "../lib/Pill.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { follow, neighbour, RowCursor, rowKeys } from "../lib/rowKeys.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import type { FunctionFilter } from "./filter";
  import { isKind, keyOf, type InvocationList } from "./invocationList.svelte";

  /** The invocations of a function. The user can choose one to see its log. */
  let {
    stage,
    list,
    filter,
    origins,
    numbers,
    cold,
    shown = $bindable(),
    selected = $bindable(),
  }: {
    stage: Stage;
    list: InvocationList;
    filter: FunctionFilter;
    /** The executions that are known to have started them, by request ID. */
    origins: { [id: string]: Origin | undefined };
    /** What CloudWatch has counted in the same period, if known. */
    numbers: Numbers | undefined;
    /** How many cold starts the logs of the period have, if known. */
    cold: ColdStarts | undefined;
    /** The invocations in the table. */
    shown: Invocation[];
    selected: string;
  } = $props();

  const navigation = useNavigation();

  const kinds = [InvocationKind.InvocationsAll, InvocationKind.InvocationsFailed, InvocationKind.InvocationsCold];
  const language = $derived(preferences.view.activeLanguage);
  const kind = $derived(filter.value?.invocations ?? InvocationKind.InvocationsAll);
  let search = $state("");
  /** Whether the user is choosing a period by hand. */
  let choosing = $state(false);
  const query = $derived(search.trim().toLowerCase());
  /** More rows at once make the window slow. */
  const batch = 500;
  let limit = $state(batch);
  const visible = $derived(list.all.filter((i) => isKind(i, kind) && i.requestId.includes(query)));

  $effect.pre(() => {
    shown = visible.slice(0, limit);
  });

  // The list knows the newest invocations only, so it has to look for the rest.
  const expected = $derived.by(() => {
    if (query) return undefined;
    if (kind === InvocationKind.InvocationsFailed) return numbers?.errors;
    return kind === InvocationKind.InvocationsCold && cold?.complete ? cold.count : undefined;
  });
  $effect(() => {
    void [kind, query, list];
    limit = batch;
  });
  $effect(() => {
    const [wantedKind, wantedId, current, hits] = [kind, query, list, expected];
    if (wantedKind === InvocationKind.InvocationsAll && !wantedId) {
      untrack(() => current.look(undefined));
      return undefined;
    }
    // The user may still be typing.
    const timer = setTimeout(() => current.look((i) => isKind(i, wantedKind) && i.requestId.includes(wantedId), hits), wantedId ? 750 : 0);
    return () => clearTimeout(timer);
  });

  const loaded = (kind: InvocationKind) => list.all.filter((i) => isKind(i, kind)).length;
  /** How many there are in the whole period, or at least how many are known. Empty if nothing is. */
  function count(kind: InvocationKind): string {
    if (kind === InvocationKind.InvocationsAll && numbers) return number(Math.max(numbers.calls, loaded(kind)));
    if (kind === InvocationKind.InvocationsFailed && numbers) return number(Math.max(numbers.errors, loaded(kind)));
    const counted = kind === InvocationKind.InvocationsCold ? cold : undefined;
    if (!counted && list.loading && !list.all.length) return "";
    const known = number(Math.max(counted?.count ?? 0, loaded(kind)));
    return counted?.complete || !list.more ? known : `${known}+`;
  }
  /** CloudWatch counts full steps, so its numbers include errors just before or after a period from – to. */
  const comparable = $derived(!!filter.value && !isCustom(filter.value));
  /** Errors that CloudWatch has counted, but that the logs do not show. */
  const unrecognised = $derived(comparable && kind === InvocationKind.InvocationsFailed && !query && !list.more && !list.loading && !list.error ? (numbers?.errors ?? 0) - loaded(kind) : 0);
  const progress = $derived(
    numbers ? t("invocations.progress", { count: number(list.all.length), total: count(InvocationKind.InvocationsAll) }) : t("invocations.progressOnly", { count: number(list.all.length) }),
  );
  const cursor = new RowCursor();
  onDestroy(() => cursor.stop());
  /** The key of the marked invocation. Its log is shown once the key rests. */
  const marked = $derived(cursor.pending || selected);

  function step(direction: 1 | -1) {
    const next = neighbour(shown, shown.find((i) => keyOf(i) === marked), direction);
    if (next) cursor.moveTo(keyOf(next), () => (selected = keyOf(next)));
  }

  function toggle(i: Invocation) {
    cursor.stop();
    selected = selected === keyOf(i) ? "" : keyOf(i);
  }
</script>

<div class="panel">
  <div class="bar">
    <strong>{t("function.calls")}</strong>
    {#each kinds as k (k)}
      <Pill pressed={kind === k} onclick={() => filter.change({ invocations: k })}>{t(`invocations.${k as "all"}`)} {count(k)}</Pill>
    {/each}
    {#if filter.value}<PeriodChip range={filter.value} bind:choosing onchange={(range) => filter.change(range)} />{/if}
    <input class="control search" type="search" placeholder={t("invocations.search")} aria-label={t("invocations.search")} bind:value={search} />
  </div>
  {#if filter.value}<PeriodForm range={filter.value} bind:choosing onchange={(range) => filter.change(range)} />{/if}
  <div class="scroll" {@attach rowKeys(`invocations|${list.stageId}|${list.name}`, step)}>
    {#if list.searching}
      <p class="search" role="status">{t("invocations.searching")} {progress} <Button onclick={() => list.pause()}>{t("logs.pause")}</Button></p>
    {/if}
    {#if list.error}<Problem error={list.error} retry={() => list.refresh()} />{/if}
    <table>
      <thead>
        <tr>
          <th>{t("executions.status")}</th>
          <th class="started">{t("executions.started")}</th>
          <th class="number">{t("executions.duration")}</th>
          <th class="number wide">{t("service.memory")}</th>
          <th>{t("invocations.init")}</th>
          <th title={t("invocations.origin.note")}>Execution</th>
          <th class="wide">Request-ID</th>
        </tr>
      </thead>
      <tbody>
        {#each shown as i (keyOf(i))}
          {const origin = $derived(origins[i.requestId])}
          <tr class={{ selected: keyOf(i) === marked }} onclick={() => toggle(i)} {@attach keyOf(i) === marked && follow}>
            <td><button type="button" aria-pressed={keyOf(i) === marked}><StatusLabel status={`invocation.${i.outcome}`} title={i.outcome === "ended" ? t("invocations.ended.note") : undefined} /></button></td>
            <td>{dateTime(new Date(i.started), language, true)}</td>
            <td class="number">{milliseconds(i.duration, language)}</td>
            <td class="number wide">{number(i.memoryUsed)} MB</td>
            <td>{#if i.init}+ {milliseconds(i.init, language)}{:else}<span class="muted">–</span>{/if}</td>
            <td>
              {#if origin}
                <button
                  type="button"
                  class="origin"
                  title={executionName(origin.execution)}
                  onclick={(e) => (e.stopPropagation(), navigation.go({ stageId: stage.id, view: "execution", execution: origin.execution, step: origin.step }))}
                >
                  <Icon name="flow" size={12} />{shortName(nameOf(origin.execution))}
                </button>
              {:else}
                <span class="muted" title={t("invocations.origin.note")}>–</span>
              {/if}
            </td>
            <td class="wide" title={i.requestId}><code>{i.requestId.slice(0, 8)}</code></td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#if list.loading && !list.all.length}
      <p role="status">{t("list.loading")}</p>
    {:else if list.missing}
      <p>{t("invocations.missing")}</p>
    {:else if !list.error}
      {#if unrecognised > 0}
        <p>{t("invocations.unrecognised", { total: number(numbers!.errors), count: number(loaded(kind)) })}</p>
      {:else if !visible.length && expected === 0 && !list.loading}
        <p>{t(kind === InvocationKind.InvocationsCold ? "invocations.noCold" : "invocations.noErrors")}</p>
      {:else if !visible.length && !list.more && !list.loading}
        <p>{t(list.all.length ? "list.noMatch" : "invocations.none")}</p>
      {/if}
      {#if visible.length > limit}
        <p><Button onclick={() => (limit += batch)}>{t("list.more")}</Button></p>
      {:else if list.more && !list.searching}
        <p>{progress} <Button disabled={list.loading} onclick={() => ((limit += batch), list.loadMore())}>{t(kind === InvocationKind.InvocationsAll && !query ? "invocations.more" : "invocations.searchOn")}</Button></p>
      {/if}
    {/if}
  </div>
</div>

<style>
  .panel {
    min-width: 0;
    container-type: inline-size;
  }
  .bar {
    white-space: nowrap;
  }
  .started {
    width: 128px;
  }
  .number {
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .panel .scroll > .search {
    position: sticky;
    z-index: 2;
    top: 0;
    padding: 6px 12px;
    border-bottom: 1px solid var(--line);
    background: var(--bg);
  }
  .origin {
    max-width: 100%;
    color: var(--accent);
  }
  tr.selected {
    background: var(--selected);
  }
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  @container (width < 620px) {
    .wide {
      display: none;
    }
  }
</style>
