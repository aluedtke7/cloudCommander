<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind, Service, type Database } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/rds";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { bytes } from "../lib/format";
  import { latestOf } from "../lib/history";
  import Icon from "../lib/Icon.svelte";
  import { number, percent } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import Pill from "../lib/Pill.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import Sparkline from "../lib/Sparkline.svelte";
  import { stages } from "../lib/stages.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { connectionsOf, engineText, freeShare, groupsOf, hasKind, isBusy, isLow, isStopped, maintenanceText, visibleOf } from "./databases";
  import { changes } from "./changes.svelte";
  import DatabaseStatus from "./DatabaseStatus.svelte";
  import { filterOf } from "./filter";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const databases = new Polled(
    () => Service.Databases(stage.id),
    (list) => (changes.settling ? 20_000 : list?.databases?.some(isBusy) ? 30_000 : 300_000),
  );
  const numbers = new Polled(
    () => {
      const asked = running;
      return Service.Numbers(stage.id, asked.map((database) => database.name)).then((found) => byArn(asked, found));
    },
    () => 300_000, // AWS charges for every number
  );
  const rooms = new Polled(
    () => {
      const asked = measured;
      return Service.Storage(stage.id, asked.map((database) => database.name)).then((found) => byArn(asked, found));
    },
    () => 3_600_000, // it has a number for every hour
  );
  untrack(() => {
    filter.load();
    databases.refresh();
  });
  onDestroy(() => {
    databases.stop();
    numbers.stop();
    rooms.stop();
    beside.stop();
  });

  const byArn = <T,>(asked: Database[], found: T[] | null) => new Map(asked.map((database, i) => [database.arn, found?.[i]]));

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(databases.value?.databases ?? []);
  const groups = $derived(groupsOf(all));
  /** A cluster has no numbers of its own, and a stopped database has none at all. */
  const running = $derived(all.filter((database) => !database.isCluster && !isStopped(database)));
  const measured = $derived(running.filter((database) => database.storage > 0));
  const runningKey = $derived(running.map((database) => database.arn).join());
  /** The free storage has to fit the size, which somebody may have changed. */
  const measuredKey = $derived(measured.map((database) => `${database.arn} ${database.storage}`).join());
  $effect(() => {
    if (runningKey) untrack(() => numbers.refresh());
  });
  $effect(() => {
    if (measuredKey) untrack(() => rooms.refresh());
  });

  // The user has changed something in another view.
  let seen = changes.count;
  $effect(() => {
    if (changes.count === seen) return;
    seen = changes.count;
    untrack(() => databases.refresh());
  });

  const visible = $derived(filter.value ? visibleOf(groups, filter.value, rooms.value, stages.now) : []);
  const kinds = $derived(
    [Kind.KindLow, Kind.KindMaintenance, Kind.KindStopped]
      .map((kind) => ({ kind, count: groups.filter((group) => hasKind(group, kind, rooms.value, stages.now)).length }))
      .filter(({ kind, count }) => count || filter.value?.kinds?.includes(kind)),
  );
  const membersOf = $derived(new Map(groups.map(({ first, members }) => [first.arn, members])));

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "database" ? route.database : "";
  });
  const routeOf = ({ arn }: Database): Route => ({ stageId: stage.id, view: "database", database: arn });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (database) => database.arn, routeOf);

  function toggle(kind: Kind) {
    const old = filter.value!.kinds ?? [];
    filter.change({ kinds: old.includes(kind) ? old.filter((other) => other !== kind) : [...old, kind] });
  }

  function refresh() {
    databases.refresh();
    if (running.length) numbers.refresh();
    if (measured.length) rooms.refresh();
  }

  const day = (date: string) => new Date(date).toLocaleDateString(language, { day: "numeric", month: "short" });
  const connections = (database: Database) =>
    database.isCluster ? connectionsOf((membersOf.get(database.arn) ?? []).map((member) => numbers.value?.get(member.arn))) : latestOf(numbers.value?.get(database.arn)?.connections);
</script>

<div class="view">
  <ViewHeader {stage} title="RDS">
    {#if databases.value}<span class="muted">{t("databases.count", { count: number(groups.length) })}</span>{/if}
    {#snippet actions()}
      {#if databases.updated}<span class="muted">{t("list.updated", { time: databases.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={databases.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if databases.error}<Problem error={databases.error} retry={() => databases.refresh()} />{/if}
  {#if databases.value?.clustersError}<Problem error={databases.value.clustersError} title={t("databases.clusters.failed")} retry={() => databases.refresh()} />{/if}
  {#if databases.value?.maintenanceError}<Problem error={databases.value.maintenanceError} title={t("databases.maintenance.failed")} retry={() => databases.refresh()} />{/if}
  {#if numbers.error}<Problem error={numbers.error} title={t("queues.numbers.failed")} retry={() => numbers.refresh()} />{/if}
  {#if rooms.error}<Problem error={rooms.error} title={t("databases.storage.failed")} retry={() => rooms.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if databases.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.kinds?.length} onclick={() => filter.change({ kinds: [] })}>{t("flow.filter.all")} {number(groups.length)}</Pill>
        {#each kinds as { kind, count } (kind)}
          <Pill pressed={!!filter.value.kinds?.includes(kind)} title={kind === Kind.KindLow ? t("databases.kind.low.note") : undefined} onclick={() => toggle(kind)}>{t(`databases.kind.${kind as "low"}`)} {number(count)}</Pill>
        {/each}
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("databases.search")}
          aria-label={t("databases.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`databases|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="engine wide">Engine</th>
              <th class="status">{t("executions.status")}</th>
              <th class="number cpu">CPU</th>
              <th class="history wide roomy">{t("queues.history")}</th>
              <th class="number connections wide">{t("databases.connections")}</th>
              <th class="number free">{t("databases.free")}</th>
              <th class="maintenance wide">{t("databases.maintenance")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible.slice(0, limit) as database (database.arn)}
              {const n = $derived(numbers.value?.get(database.arn))}
              {const room = $derived(rooms.value?.get(database.arn))}
              {const share = $derived(freeShare(database, room))}
              {const low = $derived(isLow(database, room, stages.now))}
              {const cpu = $derived(latestOf(n?.cpu))}
              {const connected = $derived(connections(database))}
              {const isMember = $derived(!!database.cluster && !databases.value.clustersError)}
              <tr class={{ selected: database.arn === beside.marked }} onclick={() => beside.choose(database)} oncontextmenu={(e) => offerPlaces(e, routeOf(database))} {@attach database.arn === beside.marked && follow}>
                <td title={database.name} class={{ member: isMember }}><button type="button" aria-pressed={database.arn === beside.marked}><Icon name={database.isCluster ? "layers" : "database"} size={13} /><span>{database.name}</span></button></td>
                <td class="wide" title={engineText(database)}>{#if isMember}<span class="muted">{t(database.writer ? "databases.writer" : "databases.reader")}</span>{:else}{engineText(database)}{/if}</td>
                <td><DatabaseStatus {database} /></td>
                <td class="number">{cpu === undefined ? "–" : percent(cpu)}</td>
                <td class="wide roomy">{#if n && cpu !== undefined}<Sparkline values={n.cpu!} label={t("databases.history.of", { name: database.name })} width={96} height={22} />{/if}</td>
                <td class="number wide">{connected === undefined ? "–" : number(Math.round(connected))}</td>
                <td class="number">
                  {#if share !== undefined}
                    <span class={{ bad: low }}>{#if low}<Icon name="warning" size={12} />{/if}{bytes(room!.free!, language)} ({percent(share)})</span>
                  {:else if database.isCluster && !database.storage}
                    <span class="muted" title={t("databases.grows.note")}>{t("databases.grows")}</span>
                  {:else}–{/if}
                </td>
                <td class="wide" title={database.maintenance?.map((m) => m.description || m.action).join("\n")}>{maintenanceText(database.maintenance, day) || "–"}</td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}
          <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "databases.none")}</p>
        {:else}
          <p class="note">{t("databases.note")}</p>
        {/if}
      </div>
    </div>
  {:else if !databases.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .engine {
    width: 18%;
  }
  .status {
    width: 152px;
  }
  .cpu {
    width: 52px;
  }
  .history {
    width: 112px;
  }
  .connections {
    width: 92px;
  }
  .free {
    width: 124px;
  }
  .maintenance {
    width: 138px;
  }
  .number {
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .panel td.member {
    padding-left: 30px;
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
  .note {
    font-size: var(--note-size);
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
  /* Next to a database, there is only room for the most important columns. */
  @container (width < 900px) {
    .wide {
      display: none;
    }
  }
</style>
