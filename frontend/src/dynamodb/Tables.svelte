<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind, Service, type Table } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { routeOfArn } from "../lib/arns";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { bytes } from "../lib/format";
  import { totalOf } from "../lib/history";
  import Icon from "../lib/Icon.svelte";
  import { decimal, number } from "../lib/localized";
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
  import { isOfKind, latestPerMinute, matches, measuredOf, type More } from "./tables";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);
  /** The step of the numbers in seconds. */
  const numberStep = 300;

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const tables = new Polled(
    () => Service.Tables(stage.id),
    () => 300_000, // it takes a call for every table
  );
  const numbers = new Polled(
    () => {
      const asked = readable;
      return Service.Numbers(stage.id, asked.map(measuredOf)).then((found) => new Map(asked.map((table, i) => [table.name, found?.[i]])));
    },
    () => 300_000, // AWS charges for every number
  );
  const backups = new Polled(
    () => Service.Backups(stage.id, readable.map((table) => table.name)),
    () => 1_800_000, // AWS allows few of these calls, and the answer hardly ever changes
  );
  untrack(() => {
    filter.load();
    tables.refresh();
  });
  onDestroy(() => {
    tables.stop();
    numbers.stop();
    backups.stop();
    beside.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(tables.value?.tables ?? []);
  const readable = $derived(all.filter((table) => !table.error));
  const names = $derived(readable.map((table) => table.name).join());
  $effect(() => {
    if (!names) return;
    untrack(() => {
      numbers.refresh();
      backups.refresh();
    });
  });
  const moreOf = $derived(({ name }: Table): More => ({ numbers: numbers.value?.get(name), backup: backups.value?.[name] }));
  const visible = $derived(filter.value ? all.filter((table) => matches(table, filter.value!, moreOf(table))) : []);
  const kinds = $derived(
    [Kind.KindThrottled, Kind.KindStream, Kind.KindUnprotected]
      .map((kind) => ({ kind, count: all.filter((table) => isOfKind(table, kind, moreOf(table))).length }))
      .filter(({ kind, count }) => count || filter.value?.kinds?.includes(kind)),
  );
  /** Why some backups are not known. One reason is enough, it is mostly a missing permission. */
  const backupError = $derived(backups.error || Object.values(backups.value ?? {}).find((b) => b?.error)?.error);

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "table" ? route.table : "";
  });
  const routeOf = ({ name }: Table): Route => ({ stageId: stage.id, view: "table", table: name });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (table) => table.name, routeOf);

  function toggle(kind: Kind) {
    const old = filter.value!.kinds ?? [];
    filter.change({ kinds: old.includes(kind) ? old.filter((other) => other !== kind) : [...old, kind] });
  }

  function refresh() {
    tables.refresh();
    if (!readable.length) return;
    numbers.refresh();
    backups.refresh();
  }

  /** Opens something else than the row it is in. */
  function open(e: MouseEvent, route: Route) {
    e.stopPropagation();
    pane.navigation.go(route);
  }

  const capacityOf = ({ onDemand, capacity }: Table) => (onDemand || !capacity ? t("tables.onDemand") : `${number(capacity.read)} / ${number(capacity.write)}`);
</script>

<div class="view">
  <ViewHeader {stage} title="DynamoDB">
    {#if tables.value}<span class="muted">{t("tables.count", { count: number(all.length) })}</span>{/if}
    {#snippet actions()}
      {#if tables.updated}<span class="muted">{t("list.updated", { time: tables.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={tables.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if tables.error}<Problem error={tables.error} retry={() => tables.refresh()} />{/if}
  {#if tables.value?.consumersError}<Problem error={tables.value.consumersError} title={t("tables.consumers.failed")} retry={() => tables.refresh()} />{/if}
  {#if numbers.error}<Problem error={numbers.error} title={t("queues.numbers.failed")} retry={() => numbers.refresh()} />{/if}
  {#if backupError}<Problem error={backupError} title={t("tables.backups.failed")} retry={() => backups.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if tables.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.kinds?.length} onclick={() => filter.change({ kinds: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each kinds as { kind, count } (kind)}
          <Pill pressed={!!filter.value.kinds?.includes(kind)} title={kind === Kind.KindUnprotected ? t("tables.kind.unprotected.note") : undefined} onclick={() => toggle(kind)}>{t(`tables.kind.${kind as "stream"}`)} {number(count)}</Pill>
        {/each}
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("tables.search")}
          aria-label={t("tables.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`tables|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="capacity wide" title={t("tables.capacity.note")}>{t("tables.capacity")}</th>
              <th class="number items" title={t("tables.counted")}>{t("tables.items")}</th>
              <th class="number size" title={t("tables.counted")}>{t("tables.size")}</th>
              <th class="number rate wide" title={t("tables.rate.note")}>{t("tables.reads")}</th>
              <th class="history wide roomy">{t("queues.history")}</th>
              <th class="number rate wide" title={t("tables.rate.note")}>{t("tables.writes")}</th>
              <th class="number throttled" title={t("tables.throttled.note")}>{t("tables.throttled")}</th>
              <th class="stream wide">{t("tables.stream")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible.slice(0, limit) as table (table.name)}
              {const n = $derived(moreOf(table).numbers)}
              {const missing = $derived(!table.error && numbers.loading && !n ? "…" : "–")}
              {const throttled = $derived(totalOf(n?.throttled))}
              <tr class={{ selected: table.name === beside.marked }} onclick={() => beside.choose(table)} oncontextmenu={(e) => offerPlaces(e, routeOf(table))} {@attach table.name === beside.marked && follow}>
                <td title={table.name}><button type="button" aria-pressed={table.name === beside.marked}><Icon name="table" size={13} /><span>{table.name}</span></button></td>
                {#if table.error}
                  <td class="wide"></td>
                  <td colspan="2" class="muted" title={table.error}>{t("service.unreadable")}</td>
                {:else}
                  <td class="wide" title={table.status}>{capacityOf(table)}{#if table.status !== "ACTIVE"}&nbsp;<span class="muted">{table.status}</span>{/if}</td>
                  <td class="number">{number(table.items)}</td>
                  <td class="number">{bytes(table.size, language)}</td>
                {/if}
                <td class="number wide">{n ? decimal(latestPerMinute(n.reads, numberStep)) : missing}</td>
                <td class="wide roomy">
                  {#if totalOf(n?.reads)}<Sparkline values={n!.reads!} label={t("tables.history.of", { name: table.name })} width={96} height={22} />{/if}
                </td>
                <td class="number wide">{n ? decimal(latestPerMinute(n.writes, numberStep)) : missing}</td>
                <td class="number">
                  {#if throttled}<strong class="bad"><Icon name="cross" size={12} />{number(throttled)}</strong>{:else}{n ? 0 : missing}{/if}
                </td>
                <td class="wide" title={(table.consumers ?? []).map((c) => c.name).join("\n")}>
                  {#each table.consumers ?? [] as consumer, i (consumer.arn)}
                    {const route = $derived(routeOfArn(consumer.arn, stage))}
                    {i ? ", " : ""}{#if route}<button type="button" class="link" onclick={(e) => open(e, route)}><span>{consumer.name}</span></button>{:else}{consumer.name}{/if}
                  {:else}
                    <span class="muted">{table.stream && !tables.value.consumersError ? t("tables.stream.nobody") : "–"}</span>
                  {/each}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}
          <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "tables.none")}</p>
        {/if}
      </div>
    </div>
  {:else if !tables.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .capacity {
    width: 92px;
  }
  .items {
    width: 92px;
  }
  .size {
    width: 72px;
  }
  .rate {
    width: 92px;
  }
  .history {
    width: 112px;
  }
  .throttled {
    width: 76px;
  }
  .stream {
    width: 16%;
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
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--bad);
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
  /* Next to a table, there is only room for the most important columns. */
  @container (width < 900px) {
    .wide {
      display: none;
    }
  }
</style>
