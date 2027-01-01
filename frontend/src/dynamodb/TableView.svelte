<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { IndexKind, Service, type Capacity, type Index, type Key, type Measured } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { routeOfArn } from "../lib/arns";
  import Button from "../lib/Button.svelte";
  import { toPoints } from "../lib/chart";
  import { bytes, dateTime } from "../lib/format";
  import { firstTime, totalOf } from "../lib/history";
  import type { Key as TextKey } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import LineChart from "../lib/LineChart.svelte";
  import { decimal, number, percent } from "../lib/localized";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import Uses from "../uses/Uses.svelte";
  import Sparkline from "../lib/Sparkline.svelte";
  import Tile from "../lib/Tile.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import Warning from "../lib/Warning.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { keysText, latestPerMinute, measuredOf, perMinute, throttledParts } from "./tables";

  const { navigation } = usePane();
  let { stage, name }: { stage: Stage; name: string } = $props();

  // The parent creates a new view for every table.
  const details = new Polled(
    () => Service.Details(stage.id, name),
    () => 300_000,
  );
  const activity = new Polled(
    () => Service.Activity(stage.id, measured!),
    () => 300_000, // AWS charges for every number
  );
  untrack(() => details.refresh());
  onDestroy(() => {
    details.stop();
    activity.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(details.value);
  const a = $derived(activity.value);
  const table = $derived(d?.table);
  const measured = $derived<Measured | undefined>(table && measuredOf(table));
  const measuredKey = $derived(JSON.stringify(measured));
  $effect(() => {
    if (measuredKey) untrack(() => activity.refresh());
  });

  let uses = $state<Uses>();
  function refresh() {
    details.refresh();
    uses?.refresh();
    if (measured) activity.refresh();
  }

  const throttled = $derived(totalOf(a?.throttled));
  const throttledSince = $derived(a && firstTime(a.throttled, a.start, a.step));
  const culprits = $derived(throttledParts(a?.parts));
  const begin = $derived(new Date(a?.start ?? 0).getTime());
  const line = (title: string, values: (number | null)[] | null) => ({ name: title, step: a!.step, points: toPoints(perMinute(values, a!.step), a!.start, a!.step) });

  /** How much of what the table takes was used of late. */
  function shareNote(used: number, limit: number | undefined): string {
    if (!a || !table) return "";
    if (!limit) return t("table.noLimit");
    return t("table.share", { percent: percent((100 * used) / (limit * 60)), limit: number(limit * 60) });
  }
  const reading = $derived(latestPerMinute(a?.reads, a?.step ?? 300));
  const writing = $derived(latestPerMinute(a?.writes, a?.step ?? 300));

  const throttlesOf = $derived((index: Index) => {
    const part = a?.parts?.find((p) => p.index === index.name);
    return part && (part.readThrottles ?? 0) + (part.writeThrottles ?? 0);
  });
  const partName = (index: string) => (index ? t("table.throttled.index", { name: index }) : t("table.throttled.table"));
  const keyText = ({ name: attribute, type }: Key) => (type ? `${attribute} (${t(`table.key.${type}` as TextKey)})` : attribute);

  function capacityText(onDemand: boolean, capacity: Capacity | null): string {
    if (!capacity) return t("tables.onDemand");
    const text = (n: number) => (n ? number(n) : t("table.capacity.unlimited"));
    return t(onDemand ? "table.capacity.limited" : "table.capacity.provisioned", { read: text(capacity.read), write: text(capacity.write) });
  }

  const projectionText = ({ projection, attributes }: Index) => (projection ? t(`table.projection.${projection}` as TextKey, { attributes: (attributes ?? []).join(", ") }) : "");
  const time = (at: string | null) => (at ? dateTime(new Date(at), language) : "–");
</script>

<div class="view">
  <ViewHeader {stage} title={name} resource={resourceOf({ stageId: stage.id, view: "table", table: name })}>
    {#if table && table.status !== "ACTIVE"}<span class="muted">{table.status}</span>{/if}
    {#snippet actions()}
      <Button primary onclick={() => navigation.go({ stageId: stage.id, view: "items", table: name })}><Icon name="search" />{t("items.open")}</Button>
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if d && table}
    <div class="tiles">
      <Tile label={t("tables.reads")} value={a ? decimal(reading) : "–"} note={shareNote(reading, table.capacity?.read)} hint={t("tables.rate.note")} error={activity.error}>
        {#if totalOf(a?.reads)}<Sparkline values={a!.reads!} label={t("tables.history.of", { name })} />{/if}
      </Tile>
      <Tile label={t("tables.writes")} value={a ? decimal(writing) : "–"} note={shareNote(writing, table.capacity?.write)} hint={t("tables.rate.note")} error={activity.error}>
        {#if totalOf(a?.writes)}<Sparkline values={a!.writes!} label={t("table.usage.history")} />{/if}
      </Tile>
      <Tile
        label={t("tables.throttled")}
        value={a ? number(throttled) : "–"}
        note={throttledSince === undefined ? t("topic.period") : t("topic.failed.since", { time: new Date(throttledSince).toLocaleTimeString(language, { timeStyle: "short" }) })}
        hint={t("tables.throttled.note")}
        error={activity.error}
        bad={throttled > 0}
      />
    </div>
    {#if culprits.length}
      <Warning>
        {t("table.throttled.by")}
        {culprits.map(({ index, access, count }) => t(`table.throttled.${access}`, { part: partName(index), count: number(count) })).join(", ")}.
        {#if culprits.some((c) => c.index && c.access === "writes")}{t("table.throttled.index.note")}{/if}
      </Warning>
    {/if}
    <div class="panel">
      <div class="bar"><strong>{t("table.usage")}</strong><span class="muted">{t("table.usage.note")}</span></div>
      {#if activity.error}
        <Problem error={activity.error} retry={() => activity.refresh()} />
      {:else if a && (totalOf(a.reads) || totalOf(a.writes))}
        <LineChart
          series={[line(t("table.reads"), a.reads), line(t("table.writes"), a.writes)]}
          start={begin}
          end={begin + (a.reads?.length ?? 0) * a.step * 1000}
          height={130}
          label={t("table.usage.history")}
        />
      {:else}
        <p class="muted">{t(a ? "table.usage.none" : "list.loading")}</p>
      {/if}
    </div>
    <div class="panel">
      <div class="bar"><strong>{t("table.indexes")}</strong><span class="muted">{number(d.indexes?.length ?? 0)}</span></div>
      {#if d.indexes?.length}
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="keys">{t("table.keys")}</th>
              <th class="number size" title={t("tables.counted")}>{t("tables.size")}</th>
              <th class="number throttled" title={t("tables.throttled.note")}>{t("tables.throttled")}</th>
            </tr>
          </thead>
          <tbody>
            {#each d.indexes as index (index.name)}
              {const count = $derived(throttlesOf(index))}
              <tr>
                <td title={projectionText(index)}>
                  <strong>{index.name}</strong>
                  {#if index.kind !== IndexKind.IndexGlobal}<span class="muted">{t(index.kind === IndexKind.IndexLocal ? "table.index.local" : "table.index.vector")}</span>{/if}
                  {#if index.status && index.status !== "ACTIVE"}<span class="muted">{index.status}</span>{/if}
                </td>
                <td title={[...(index.keys.partition ?? []), ...(index.keys.sort ?? [])].map(keyText).join("\n")}>{keysText(index.keys) || "–"}</td>
                <td class="number">{bytes(index.size, language)}</td>
                <td class="number" title={index.kind === IndexKind.IndexLocal ? t("table.index.local.note") : undefined}>
                  {#if count}<strong class="bad"><Icon name="cross" size={12} />{number(count)}</strong>{:else}{count ?? "–"}{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {:else}
        <p class="muted">{t("table.indexes.none")}</p>
      {/if}
    </div>
    <Uses bind:this={uses} {stage} about="table" load={(fresh) => Service.Uses(stage.id, table.name, table.arn, fresh)} />
    <div class="panel">
      <div class="bar"><strong>{t("service.config")}</strong></div>
      <dl>
        <dt>{t("table.keys")}</dt>
        <dd>{[...(table.keys.partition ?? []), ...(table.keys.sort ?? [])].map(keyText).join(", ")}</dd>
        <dt>{t("tables.items")}</dt>
        <dd title={t("tables.counted")}>{number(table.items)}, {bytes(table.size, language)}</dd>
        <dt>{t("tables.capacity")}</dt>
        <dd>{capacityText(table.onDemand, table.capacity)}</dd>
        <dt>Stream</dt>
        <dd title={d.consumersError || table.stream}>
          {#if table.stream}
            {#each table.consumers ?? [] as consumer (consumer.arn)}
              {const route = $derived(routeOfArn(consumer.arn, stage))}
              <div>{#if route}<button type="button" class="link" onclick={() => navigation.go(route)}>{consumer.name}</button>{:else}{consumer.name}{/if}{#if consumer.disabled}&nbsp;<span class="muted">({t("function.trigger.disabled")})</span>{/if}</div>
            {:else}
              <div class="muted">{t(d.consumersError ? "service.unreadable" : "tables.stream.nobody")}</div>
            {/each}
            {#if d.streamView}<div class="muted">{t(`table.stream.${d.streamView}` as TextKey)}</div>{/if}
          {:else}
            <span class="muted">{t("table.stream.off")}</span>
          {/if}
        </dd>
        <dt>{t("table.expiry")}</dt>
        <dd title={d.expiryError}>{#if d.expiry}{t("table.expiry.value", { attribute: d.expiry })}{:else}<span class="muted">{t(d.expiryError ? "service.unreadable" : "table.expiry.none")}</span>{/if}</dd>
        <dt>{t("table.backup")}</dt>
        <dd title={d.backup.error}>
          {#if d.backup.enabled}{t("table.backup.range", { from: time(d.backup.earliest), to: time(d.backup.latest) })}{:else if d.backup.error}<span class="muted">{t("service.unreadable")}</span>{:else}<span class="late"><Icon name="warning" size={12} />{t("table.backup.none")}</span>{/if}
        </dd>
        <dt>{t("table.protection")}</dt>
        <dd>{t(d.protected ? "table.protection.on" : "table.protection.off")}</dd>
        {#if d.infrequentAccess}
          <dt>{t("table.class")}</dt>
          <dd>{t("table.class.infrequent")}</dd>
        {/if}
        {#if d.replicas?.length}
          <dt>{t("table.replicas")}</dt>
          <dd>{d.replicas.map((r) => (r.status === "ACTIVE" ? r.region : `${r.region} (${r.status})`)).join(", ")}</dd>
        {/if}
        <dt>{t("queue.encryption")}</dt>
        <dd>{d.kmsKey ? `KMS, ${d.kmsKey}` : t("table.encryption.aws")}</dd>
      </dl>
    </div>
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    overflow: auto;
  }
  .tiles {
    flex: none;
    display: flex;
    gap: 10px;
  }
  .panel {
    flex: none;
  }
  .panel p {
    padding: 10px 14px;
    overflow-wrap: anywhere;
  }
  .keys {
    width: 38%;
  }
  .size {
    width: 72px;
  }
  .throttled {
    width: 80px;
  }
  .number {
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  td {
    height: auto;
    padding-top: 6px;
    padding-bottom: 6px;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .late,
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--warn);
  }
  .bad {
    color: var(--bad);
  }
  dl {
    margin: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 5px 14px;
    user-select: text;
    -webkit-user-select: text;
  }
  dt {
    color: var(--muted);
  }
  dd {
    min-width: 0;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .link {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
    text-align: left;
  }
</style>
