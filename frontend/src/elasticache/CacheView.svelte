<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Form, Role, Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/elasticache";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { toPoints } from "../lib/chart";
  import { bytes, nameOf } from "../lib/format";
  import { latestOf, totalOf } from "../lib/history";
  import Icon from "../lib/Icon.svelte";
  import LineChart from "../lib/LineChart.svelte";
  import { decimal, number, percent, precisePercent } from "../lib/localized";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import Tile from "../lib/Tile.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import Warning from "../lib/Warning.svelte";
  import FailoverDialog from "./FailoverDialog.svelte";
  import Uses from "../uses/Uses.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { buildText, engineText, isFull, measuredOf, policyText, replicatedShards, shardsText, sinceText, toneOf } from "./caches";
  import { changes } from "./changes.svelte";
  import CacheStatus from "./CacheStatus.svelte";

  const { navigation } = usePane();
  let { stage, arn }: { stage: Stage; arn: string } = $props();

  // The parent creates a new view for every cache.
  const details = new Polled(
    () => Service.Details(stage.id, arn),
    (d) => (changes.settling ? 5_000 : d && toneOf(d.cache) === "run" ? 15_000 : 300_000),
  );
  /** With several shards, only the numbers tell the new roles, and they are some minutes late. */
  const failoverTime = 10 * 60_000;
  let failedOver = -Infinity;
  const activity = new Polled(
    () => {
      const { nodes } = cache!;
      return Service.Activity(stage.id, measuredOf(cache!)).then((found) => ({ ...found, of: nodes ?? [] }));
    },
    () => (Date.now() - failedOver < failoverTime ? 60_000 : 300_000), // AWS charges for every number
  );
  untrack(() => details.refresh());
  onDestroy(() => {
    details.stop();
    activity.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(details.value);
  const cache = $derived(d?.cache);
  const a = $derived(activity.value);
  const measuredKey = $derived(cache ? JSON.stringify(measuredOf(cache)) : "");
  $effect(() => {
    if (measuredKey) untrack(() => activity.refresh());
  });

  let uses = $state<Uses>();
  /** What leads to the cache. It may get an endpoint or another node while the view is open. */
  const usesKey = $derived(JSON.stringify(d?.hosts));

  function refresh() {
    details.refresh();
    uses?.refresh();
    if (cache) activity.refresh();
  }

  /** Whether the user is asked about a failover. */
  let failing = $state(false);
  const canFail = $derived(!!d && replicatedShards(d).length > 0 && stage.protection !== Protection.ProtectionReadOnly);

  const isServerless = $derived(cache?.form === Form.FormServerless);
  const memory = $derived(latestOf(a?.memory));
  const size = $derived(latestOf(a?.bytes));
  const hits = $derived(latestOf(a?.hitRate));
  const connections = $derived(latestOf(a?.connections));
  const full = $derived(isFull(a));
  const pressure = $derived(a?.pressure ?? undefined);
  const clock = (at: string) => new Date(at).toLocaleTimeString(language, { timeStyle: "short" });

  /** What the user should know about the memory, or nothing. */
  const memoryText = $derived.by(() => {
    if (!full) return "";
    const refuses = d?.policy === "noeviction" ? ` ${t("cache.full.refuses")}` : "";
    if (!pressure) return t("cache.full") + refuses;
    const { before, after } = pressure;
    const compared = before !== null && after !== null ? ` ${t("cache.pressure.hits", { before: precisePercent(before), after: precisePercent(after) })}` : "";
    return t("cache.pressure", { since: sinceText(pressure, clock) }) + compared;
  });

  const begin = $derived(new Date(a?.start ?? 0).getTime());
  const line = (name: string, values: (number | null)[] | null) => ({ name, step: a!.step, points: toPoints(values, a!.start, a!.step) });
  const has = (values: (number | null)[] | null | undefined) => !!values?.some((v) => v !== null);
  const lines = $derived(a ? [...(has(a.memory) ? [line(t("caches.memory"), a.memory)] : []), ...(has(a.hitRate) ? [line(t("caches.hits"), a.hitRate)] : [])] : []);

  const encryption = $derived(d && t(d.encryptedStored ? (d.encryptedMoving ? "cache.encryption.both" : "cache.encryption.stored") : d.encryptedMoving ? "cache.encryption.moving" : "cache.encryption.none"));
  const roleText = (role: Role | undefined) => (role === Role.RolePrimary ? "Primary" : role === Role.RoleReplica ? "Replica" : "–");
  const numbersOf = $derived((cluster: string, id: string) => {
    const i = a?.of.findIndex((node) => node.cluster === cluster && node.id === id) ?? -1;
    return i < 0 ? undefined : a!.nodes?.[i];
  });
</script>

<div class="view">
  <ViewHeader {stage} title={nameOf(arn)} resource={resourceOf({ stageId: stage.id, view: "cache", cache: arn })}>
    {#if cache}<CacheStatus {cache} />{/if}
    {#snippet actions()}
      {#if canFail}<Button danger disabled={cache?.status !== "available"} title={cache?.status === "available" ? undefined : t("cache.failover.later")} onclick={() => (failing = true)}>{t("cache.failover.action")}</Button>{/if}
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if d && cache}
    <div class="tiles">
      {#if isServerless}
        <Tile label={t("caches.memory")} value={size === undefined ? "–" : bytes(size, language)} note="Serverless" hint={t("caches.memory.note")} error={activity.error} />
      {:else}
        <Tile label={t("caches.memory")} value={percent(memory)} note={buildText(cache)} hint={t("caches.memory.note")} error={activity.error} bad={full} />
      {/if}
      <Tile label={t("caches.hits")} value={precisePercent(hits)} note={pressure?.before != null ? t("cache.before", { value: precisePercent(pressure.before) }) : ""} hint={t("caches.hits.note")} error={activity.error} />
      <Tile label={t("caches.evicted")} value={a ? number(Math.round(totalOf(a.evictions))) : "–"} note={pressure ? sinceText(pressure, clock) : t("topic.period")} hint={t("caches.evicted.note")} error={activity.error} bad={!!pressure} />
      <Tile label={t("cache.connections")} value={connections === undefined ? "–" : number(Math.round(connections))} note="" error={activity.error} />
    </div>
    {#if memoryText}<Warning>{memoryText}</Warning>{/if}
    {#if d.needsRestart}<Warning>{t("cache.needsRestart")}</Warning>{/if}
    <div class="panel">
      <div class="bar"><strong>{t(isServerless ? "cache.chart.hits" : "cache.chart")}</strong><span class="muted">{t("cache.chart.unit")}</span></div>
      {#if activity.error}
        <Problem error={activity.error} retry={() => activity.refresh()} />
      {:else if lines.length}
        <LineChart series={lines} start={begin} end={begin + (a!.hitRate?.length ?? 0) * a!.step * 1000} height={130} most={100} unit=" %" label={t(isServerless ? "cache.chart.hits" : "cache.chart")} />
      {:else}
        <p class="muted">{t(a ? "cache.noNumbers" : "list.loading")}</p>
      {/if}
    </div>
    {#if cache.nodes?.length}
      <div class="panel">
        <div class="bar"><strong>{t("cache.nodes")}</strong><span class="muted">{cache.shards ? shardsText(cache.shards) : number(cache.nodes.length)}</span></div>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="role">{t("cache.role")}</th>
              <th class="zone">{t("cache.zone")}</th>
              <th class="number">{t("caches.memory")}</th>
              <th class="number cpu">CPU</th>
              <th class="number lag" title={t("cache.lag.note")}>{t("cache.lag")}</th>
            </tr>
          </thead>
          <tbody>
            {#each cache.nodes as node (`${node.cluster} ${node.id}`)}
              {const n = $derived(numbersOf(node.cluster, node.id))}
              {const nodeName = $derived(node.shard ? node.cluster : `${node.cluster} ${node.id}`)}
              <tr>
                <td title={nodeName}>{nodeName}</td>
                <td>{roleText(node.role || n?.role)}</td>
                <td title={node.zone}>{node.zone || "–"}</td>
                <td class="number">{percent(n?.memory)}</td>
                <td class="number">{percent(n?.cpu)}</td>
                <td class="number">{n?.lag == null ? "–" : t("cache.seconds", { count: decimal(n.lag) })}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    {#key usesKey}<Uses bind:this={uses} {stage} about="cache" load={(fresh) => Service.Uses(stage.id, d.hosts, fresh)} />{/key}
    <div class="panel">
      <div class="bar"><strong>{t("service.config")}</strong></div>
      <dl>
        <dt>Engine</dt>
        <dd>{engineText(cache)}{#if d.clusterError}&nbsp;<span class="muted" title={d.clusterError}>({t("service.unreadable")})</span>{/if}</dd>
        {#if d.description}
          <dt>{t("parameter.description")}</dt>
          <dd>{d.description}</dd>
        {/if}
        <dt>{t("database.endpoint")}</dt>
        <dd>{d.endpoint ? `${d.endpoint}:${d.port}` : "–"}</dd>
        {#if d.readerEndpoint}
          <dt>{t("database.endpoint.reader")}</dt>
          <dd>{d.readerEndpoint}:{d.readerPort}</dd>
        {/if}
        {#if d.policy || d.policyError}
          <dt>{t("cache.policy")}</dt>
          <dd>{#if d.policy}{policyText(d.policy)}{:else}<span class="muted" title={d.policyError}>{t("service.unreadable")}</span>{/if}</dd>
        {/if}
        {#if isServerless}
          <dt>{t("cache.limits")}</dt>
          <dd>
            {#if d.limits?.storage}<div>{t("cache.limits.storage", { count: number(d.limits.storage) })}</div>{/if}
            {#if d.limits?.units}<div>{t("cache.limits.units", { count: number(d.limits.units) })}</div>{/if}
            {#if !d.limits}{t("cache.limits.none")}{/if}
          </dd>
        {:else}
          <dt>{t("cache.type")}</dt>
          <dd>{d.nodeType || "–"}</dd>
        {/if}
        {#if d.shards && d.shards.length > 1}
          <dt>{t("cache.shards")}</dt>
          <dd>{#each d.shards as shard (shard.id)}<div>{t("cache.shard.slots", { id: shard.id, slots: shard.slots || "–" })}{#if shard.status !== "available"}&nbsp;<span class="muted">({shard.status})</span>{/if}</div>{/each}</dd>
        {/if}
        {#if cache.form !== Form.FormCluster}
          <dt>{t("cache.failover")}</dt>
          <dd>{t(d.failover ? (d.zones ? "cache.failover.zones" : "cache.failover.on") : "cache.failover.off")}</dd>
        {/if}
        <dt>{t("cache.encryption")}</dt>
        <dd>{encryption}{#if d.kmsKey}, {d.kmsKey}{/if}</dd>
        <dt>{t("cache.login")}</dt>
        <dd>{t(d.login ? "cache.login.on" : "cache.login.off")}</dd>
        <dt>{t("database.backup")}</dt>
        <dd>{d.backup.days ? t("database.backup.days", { days: number(d.backup.days), window: d.backup.window }) : t("cache.backup.none")}</dd>
        {#if d.maintenanceWindow}
          <dt>{t("database.window")}</dt>
          <dd>{d.maintenanceWindow} UTC</dd>
        {/if}
        <dt>{t("database.upgrade")}</dt>
        <dd>{t(d.autoUpgrade ? "database.upgrade.on" : "database.upgrade.off")}</dd>
        {#if !isServerless}
          <dt>{t("database.logs")}</dt>
          <dd>
            {#each d.logGroups ?? [] as group (group)}<div><button type="button" class="link" onclick={() => navigation.go({ stageId: stage.id, view: "logGroup", group })}>{group}</button></div>{:else}<span class="muted">{t("cache.logs.none")}</span>{/each}
          </dd>
        {/if}
        {#if d.created}
          <dt>{t("database.created")}</dt>
          <dd>{new Date(d.created).toLocaleDateString(language, { day: "numeric", month: "short", year: "numeric" })}</dd>
        {/if}
      </dl>
    </div>
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>
{#if failing && d}
  <FailoverDialog
    {stage}
    details={d}
    {numbersOf}
    users={uses?.users(false)}
    onchange={() => {
      changes.add();
      failedOver = Date.now();
      details.refresh();
      activity.refresh();
    }}
    onclose={() => (failing = false)}
  />
{/if}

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
  }
  .role {
    width: 78px;
  }
  .zone {
    width: 104px;
  }
  .number {
    width: 104px;
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .cpu {
    width: 52px;
  }
  .lag {
    width: 76px;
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
    max-width: 100%;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
    text-align: left;
  }
</style>
