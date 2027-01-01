<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/rds";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { routeOfArn } from "../lib/arns";
  import Button from "../lib/Button.svelte";
  import { toPoints } from "../lib/chart";
  import { bytes, dateTime, nameOf } from "../lib/format";
  import { latestOf } from "../lib/history";
  import Icon from "../lib/Icon.svelte";
  import LineChart from "../lib/LineChart.svelte";
  import { number, percent, period } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import Sparkline from "../lib/Sparkline.svelte";
  import { stages } from "../lib/stages.svelte";
  import Tile from "../lib/Tile.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import Warning from "../lib/Warning.svelte";
  import Uses from "../uses/Uses.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { engineText, freeShare, gigabyte, isBusy, isLow, leastShare, isUnfinished, maintenanceText, pendingText, snapshotNamed, snapshotText, snapshotTone } from "./databases";
  import { changes } from "./changes.svelte";
  import DatabaseActions from "./DatabaseActions.svelte";
  import DatabaseStatus from "./DatabaseStatus.svelte";
  import SnapshotStatus from "./SnapshotStatus.svelte";

  const { navigation } = usePane();
  let { stage, arn }: { stage: Stage; arn: string } = $props();

  // The parent creates a new view for every database.
  const details = new Polled(
    () => Service.Details(stage.id, arn),
    (d) => (changes.settling ? 5_000 : d && isBusy(d.database) ? 15_000 : 300_000),
  );
  const events = new Polled(
    () => Service.Events(stage.id, arn),
    () => 300_000,
  );
  const snapshots = new Polled(
    () => Service.Snapshots(stage.id, arn),
    (found) => (changes.settling ? 5_000 : found?.some(isUnfinished) ? 10_000 : 300_000),
  );
  const activity = new Polled(
    () => Service.Activity(stage.id, database!.name),
    () => 300_000, // AWS charges for every number
  );
  const room = new Polled(
    () => Service.Storage(stage.id, [database!.name]).then((found) => found?.[0]),
    () => 3_600_000, // it has a number for every hour
  );
  const memberNumbers = new Polled(
    () => {
      const asked = members;
      return Service.Numbers(stage.id, asked.map((m) => m.name)).then((found) => new Map(asked.map((m, i) => [m.arn, found?.[i]])));
    },
    () => 300_000,
  );
  untrack(() => {
    details.refresh();
    events.refresh();
  });
  onDestroy(() => [details, events, snapshots, activity, room, memberNumbers].forEach((polled) => polled.stop()));

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(details.value);
  const database = $derived(d?.database);
  const members = $derived(d?.members ?? []);
  const a = $derived(activity.value);
  const r = $derived(room.value);

  const hasNumbers = $derived(!!database && !database.isCluster);
  const hasStorage = $derived(hasNumbers && database!.storage > 0);
  /** The free storage has to fit the size, which somebody may have changed. */
  const storageKey = $derived(hasStorage && database!.storage);
  /** What leads to the database. It may get an endpoint or another role while the view is open. */
  const usesKey = $derived(JSON.stringify([d?.hosts, d?.secret]));
  /** AWS saves the instances of a cluster only together. */
  const hasSnapshots = $derived(!!database && !database.cluster);
  const memberKey = $derived(members.map((m) => m.arn).join());
  $effect(() => {
    if (hasNumbers) untrack(() => activity.refresh());
  });
  $effect(() => {
    if (storageKey) untrack(() => room.refresh());
  });
  $effect(() => {
    if (hasSnapshots) untrack(() => snapshots.refresh());
  });
  $effect(() => {
    if (memberKey) untrack(() => memberNumbers.refresh());
  });

  let uses = $state<Uses>();
  function refresh() {
    details.refresh();
    uses?.refresh();
    events.refresh();
    if (hasSnapshots) snapshots.refresh();
    if (hasNumbers) activity.refresh();
    if (hasStorage) room.refresh();
    if (members.length) memberNumbers.refresh();
  }

  /** Names a snapshot that the user has just begun. It goes on in the background. */
  let begun = $state("");
  const begunText = $derived.by(() => {
    if (snapshots.error || !snapshots.value) return t("database.snapshot.begun", { name: begun, progress: t("database.snapshot.unknown") });
    const snapshot = snapshotNamed(snapshots.value, begun);
    const tone = snapshot ? snapshotTone(snapshot) : "run";
    if (tone === "ok") return t("database.snapshot.done", { name: begun });
    if (tone === "bad") return t("database.snapshot.failed", { name: begun, status: snapshotText(snapshot!) });
    return t("database.snapshot.begun", { name: begun, progress: snapshot?.progress ? percent(snapshot.progress) : t("database.snapshot.starting") });
  });
  function changed() {
    details.refresh();
    events.refresh();
    if (hasSnapshots) snapshots.refresh();
  }

  const cpu = $derived(latestOf(a?.cpu));
  const connections = $derived(latestOf(a?.connections));
  const share = $derived(database && freeShare(database, r));
  const low = $derived(!!database && isLow(database, r, stages.now));
  const size = (gigabytes: number) => bytes(gigabytes * gigabyte, language);

  /** How long the storage lasts, if it goes on like this. */
  const lasting = $derived.by(() => {
    if (!r?.full || !database) return "";
    const hours = Math.max(1, Math.round((new Date(r.full).getTime() - stages.now) / 3_600_000));
    const text = t("database.full", { period: period(hours <= 24 ? hours : Math.round(hours / 24) * 24) });
    return `${text} ${database.mostStorage ? t("database.full.grows", { size: size(database.mostStorage) }) : t("database.full.fixed")}`;
  });

  const lowText = $derived.by(() => {
    if (database?.status === "storage-full") return t("database.low.full");
    return share !== undefined && share < leastShare ? t("database.low", { percent: percent(share) }) : "";
  });

  const startOf = (at: string) => new Date(at).getTime();
  const time = (at: string | null) => (at ? dateTime(new Date(at), language) : "–");
  const day = (at: string) => new Date(at).toLocaleDateString(language, { day: "numeric", month: "short", year: "numeric" });
  const clusterRoute = (name: string): Route => ({ stageId: stage.id, view: "database", database: arn.split(":").slice(0, 5).concat("cluster", name).join(":") });
</script>

{#snippet link(text: string, route: Route | undefined)}
  {#if route}<button type="button" class="link" onclick={() => navigation.go(route)}>{text}</button>{:else}{text}{/if}
{/snippet}

<div class="view">
  <ViewHeader {stage} title={nameOf(arn)} resource={resourceOf({ stageId: stage.id, view: "database", database: arn })}>
    {#if database}<DatabaseStatus {database} />{/if}
    {#snippet actions()}
      {#if d}<DatabaseActions {stage} details={d} {connections} usersOf={() => uses?.users(false)} onsnapshot={(name) => (begun = name)} onchange={changed} />{/if}
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if begun}<p class="muted" role="status">{begunText}</p>{/if}
  {#if d && database}
    {#if hasNumbers}
      <div class="tiles">
        <Tile label="CPU" value={percent(cpu)} note={a?.highestCpu != null ? t("database.peak", { value: percent(a.highestCpu) }) : ""} hint={t("database.cpu.history")} error={activity.error}>
          {#if cpu !== undefined}<Sparkline values={a!.cpu!} label={t("database.cpu.history")} />{/if}
        </Tile>
        <Tile label={t("databases.connections")} value={connections === undefined ? "–" : number(Math.round(connections))} note={a?.highestConnections != null ? t("database.peak", { value: number(a.highestConnections) }) : ""} hint={t("topic.period")} error={activity.error} />
        {#if hasStorage}
          <Tile label={t("databases.free")} value={r?.free != null ? bytes(r.free, language) : "–"} note={share === undefined ? "" : t("database.free.share", { percent: percent(share), size: size(database.storage) })} error={room.error} bad={low} />
        {/if}
      </div>
    {/if}
    {#if low}<Warning>{lowText} {lasting}</Warning>{/if}
    {#if d.needsRestart}<Warning>{t("database.needsRestart")}</Warning>{/if}
    {#if d.pending?.length}<Warning>{t("database.pending", { changes: pendingText(d.pending) })}</Warning>{/if}
    {#if hasStorage}
      <div class="panel">
        <div class="bar"><strong>{t("databases.free")}</strong><span class="muted">{t("database.free.unit")}</span></div>
        {#if room.error}
          <Problem error={room.error} retry={() => room.refresh()} />
        {:else if r?.history?.some((n) => n !== null)}
          <LineChart
            series={[{ name: t("databases.free"), step: r.step, points: toPoints(r.history.map((n) => (n === null ? null : n / gigabyte)), r.start, r.step) }]}
            start={startOf(r.start)}
            end={startOf(r.start) + r.history.length * r.step * 1000}
            height={130}
            unit=" GB"
            label={t("database.free.history")}
          />
          {#if lasting && !low}<p class="muted">{lasting}</p>{/if}
        {:else}
          <p class="muted">{t(room.loading ? "list.loading" : "database.noNumbers")}</p>
        {/if}
      </div>
    {/if}
    {#if hasNumbers}
      <div class="panel">
        <div class="bar"><strong>CPU</strong><span class="muted">{t("database.cpu.unit")}</span></div>
        {#if activity.error}
          <Problem error={activity.error} retry={() => activity.refresh()} />
        {:else if a?.cpu?.some((n) => n !== null)}
          <LineChart series={[{ name: "CPU", step: a.step, points: toPoints(a.cpu, a.start, a.step) }]} start={startOf(a.start)} end={startOf(a.start) + a.cpu.length * a.step * 1000} height={110} most={100} unit=" %" label={t("database.cpu.history")} />
        {:else}
          <p class="muted">{t(activity.loading ? "list.loading" : "database.noNumbers")}</p>
        {/if}
      </div>
    {:else}
      <div class="panel">
        <div class="bar"><strong>{t("database.members")}</strong><span class="muted">{number(members.length)}</span></div>
        {#if d.membersError}<Problem error={d.membersError} retry={() => details.refresh()} />{/if}
        {#if memberNumbers.error}<Problem error={memberNumbers.error} title={t("queues.numbers.failed")} retry={() => memberNumbers.refresh()} />{/if}
        {#if members.length}
          <table>
            <thead>
              <tr><th>{t("clusters.name")}</th><th class="role"></th><th class="status">{t("executions.status")}</th><th class="number">CPU</th><th class="number connections">{t("databases.connections")}</th></tr>
            </thead>
            <tbody>
              {#each members as member (member.arn)}
                {const n = $derived(memberNumbers.value?.get(member.arn))}
                {const connected = $derived(latestOf(n?.connections))}
                <tr>
                  <td title={member.name}>{@render link(member.name, routeOfArn(member.arn, stage))}</td>
                  <td class="muted">{t(member.writer ? "databases.writer" : "databases.reader")}</td>
                  <td><DatabaseStatus database={member} /></td>
                  <td class="number">{percent(latestOf(n?.cpu))}</td>
                  <td class="number">{connected === undefined ? "–" : number(Math.round(connected))}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </div>
    {/if}
    <div class="panel">
      <div class="bar"><strong>{t("database.events")}</strong><span class="muted">{t("database.events.age")}</span></div>
      {#if events.error}
        <Problem error={events.error} retry={() => events.refresh()} />
      {:else if events.value?.length}
        <div class="events">
          <table>
            <thead><tr><th class="time">{t("database.events.time")}</th><th>{t("database.events.message")}</th></tr></thead>
            <tbody>
              {#each events.value as event, i (i)}<tr><td>{time(event.at)}</td><td class="message">{event.message}</td></tr>{/each}
            </tbody>
          </table>
        </div>
      {:else}
        <p class="muted">{t(events.value ? "database.events.none" : "list.loading")}</p>
      {/if}
    </div>
    {#if hasSnapshots}
      <div class="panel">
        <div class="bar"><strong>{t("database.snapshots")}</strong><span class="muted">{t("database.snapshots.manual")}</span></div>
        {#if snapshots.error}
          <Problem error={snapshots.error} retry={() => snapshots.refresh()} />
        {:else if snapshots.value?.length}
          <div class="events">
            <table>
              <thead><tr><th>{t("clusters.name")}</th><th class="progress">{t("executions.status")}</th><th class="time">{t("database.snapshots.taken")}</th></tr></thead>
              <tbody>
                {#each snapshots.value as snapshot (snapshot.name)}
                  <tr><td title={snapshot.name}>{snapshot.name}</td><td><SnapshotStatus {snapshot} /></td><td>{time(snapshot.created)}</td></tr>
                {/each}
              </tbody>
            </table>
          </div>
        {:else}
          <p class="muted">{t(snapshots.value ? "database.snapshots.none" : "list.loading")}</p>
        {/if}
      </div>
    {/if}
    {#key usesKey}<Uses bind:this={uses} {stage} about="database" load={(fresh) => Service.Uses(stage.id, d.hosts, d.secret, fresh)} />{/key}
    <div class="panel">
      <div class="bar"><strong>{t("service.config")}</strong></div>
      <dl>
        <dt>Engine</dt>
        <dd>{engineText(database)}</dd>
        {#if database.cluster}
          <dt>{t("database.cluster")}</dt>
          <dd>{@render link(database.cluster, clusterRoute(database.cluster))}{#if !d.clusterError}, {t(database.writer ? "databases.writer" : "databases.reader")}{/if}</dd>
        {/if}
        <dt>{t("database.endpoint")}</dt>
        <dd>{d.endpoint ? `${d.endpoint}:${d.port}` : "–"}</dd>
        {#if d.readerEndpoint}
          <dt>{t("database.endpoint.reader")}</dt>
          <dd>{d.readerEndpoint}:{d.port}</dd>
        {/if}
        {#if d.schema}
          <dt>{t("database.schema")}</dt>
          <dd>{d.schema}</dd>
        {/if}
        <dt>{t("database.user")}</dt>
        <dd>{d.user || "–"}</dd>
        {#if d.secret}
          <dt>{t("database.secret")}</dt>
          <dd>{@render link("Secrets Manager", routeOfArn(d.secret, stage))}</dd>
        {/if}
        {#if d.class}
          <dt>{t("database.class")}</dt>
          <dd>{d.class}</dd>
        {/if}
        <dt>{t("database.storage")}</dt>
        <dd>
          {#if database.storage}{t(database.mostStorage ? "database.storage.most" : "database.storage.fixed", { size: size(database.storage), type: d.storageType, most: size(database.mostStorage) })}{:else}{t("databases.grows")}{/if}
        </dd>
        <dt>{t("database.zones")}</dt>
        <dd>{d.zones?.join(", ") || "–"}</dd>
        <dt>{t("database.standby")}</dt>
        <dd>{t(d.standby ? "database.standby.on" : "database.standby.off")}</dd>
        <dt>{t("database.access")}</dt>
        <dd>{#if d.public}<span class="late"><Icon name="warning" size={12} />{t("database.access.public")}</span>{:else}{t("database.access.private")}{/if}</dd>
        <dt>{t("database.backup")}</dt>
        <dd>
          {#if d.backup.days}{t("database.backup.days", { days: number(d.backup.days), window: d.backup.window })}{:else}<span class="late"><Icon name="warning" size={12} />{t("database.backup.none")}</span>{/if}
          {#if d.backup.latest}<div class="muted">{t("database.backup.latest", { time: time(d.backup.latest) })}</div>{/if}
        </dd>
        <dt>{t("databases.maintenance")}</dt>
        <dd>
          {#if d.maintenanceError}
            <span class="muted" title={d.maintenanceError}>{t("service.unreadable")}</span>
          {:else}
            {#each database.maintenance ?? [] as due, i (i)}<div>{maintenanceText([due], day)}: {due.description || due.action}</div>{:else}–{/each}
          {/if}
        </dd>
        <dt>{t("database.window")}</dt>
        <dd>{d.maintenanceWindow ? `${d.maintenanceWindow} UTC` : "–"}</dd>
        <dt>{t("database.upgrade")}</dt>
        <dd>{t(d.autoUpgrade ? "database.upgrade.on" : "database.upgrade.off")}</dd>
        {#if d.certificateEnd}
          <dt>{t("database.certificate")}</dt>
          <dd>{day(d.certificateEnd)}</dd>
        {/if}
        {#if d.source}
          <dt>{t("database.source")}</dt>
          <dd>{@render link(nameOf(d.source), routeOfArn(d.source, stage))}</dd>
        {/if}
        {#if d.replicas?.length}
          <dt>{t("database.replicas")}</dt>
          <dd>{#each d.replicas as replica (replica)}<div>{@render link(nameOf(replica), routeOfArn(replica, stage))}</div>{/each}</dd>
        {/if}
        <dt>{t("database.logs")}</dt>
        <dd>
          {#each d.logGroups ?? [] as group (group)}<div>{@render link(group, { stageId: stage.id, view: "logGroup", group })}</div>{:else}<span class="muted">{t("database.logs.none")}</span>{/each}
        </dd>
        <dt>{t("table.protection")}</dt>
        <dd>{t(d.protected ? "table.protection.on" : "table.protection.off")}</dd>
        <dt>{t("queue.encryption")}</dt>
        <dd>{d.encrypted ? `KMS${d.kmsKey ? `, ${d.kmsKey}` : ""}` : t("queue.encryption.none")}</dd>
        {#if d.created}
          <dt>{t("database.created")}</dt>
          <dd>{day(d.created)}</dd>
        {/if}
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
  .events {
    max-height: 220px;
    overflow: auto;
  }
  .time {
    width: 156px;
  }
  .progress {
    width: 168px;
  }
  .role {
    width: 82px;
  }
  .status {
    width: 124px;
  }
  .number {
    width: 62px;
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .connections {
    width: 92px;
  }
  .panel td.message {
    height: auto;
    padding-top: 6px;
    padding-bottom: 6px;
    white-space: normal;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  .late {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--warn);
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
