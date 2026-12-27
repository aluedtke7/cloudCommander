<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind, Service, type Instance } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ec2";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import Icon from "../lib/Icon.svelte";
  import { number, percent } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import Pill from "../lib/Pill.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { changes } from "./changes.svelte";
  import CheckSummary from "./CheckSummary.svelte";
  import { filterOf } from "./filter";
  import { isChanging, isOfKind, matches, shortId } from "./instances";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const instances = new Polled(
    () => Service.Instances(stage.id),
    (list) => changes.pause(!!list?.instances?.some(isChanging)),
  );
  const load = new Polled(
    () => Service.CPU(stage.id, running),
    () => 300_000, // AWS charges for every number
  );
  untrack(() => {
    filter.load();
    instances.refresh();
  });
  onDestroy(() => {
    instances.stop();
    load.stop();
    beside.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(instances.value?.instances ?? []);
  const running = $derived(all.filter((i) => i.state === "running").map((i) => i.id));
  const runningIds = $derived(running.join());
  $effect(() => {
    if (runningIds) untrack(() => load.refresh());
  });
  // Another view has changed one of them.
  let seen = changes.count;
  $effect(() => {
    if (changes.count === seen) return;
    seen = changes.count;
    untrack(() => instances.refresh());
  });
  const visible = $derived(filter.value ? all.filter((i) => matches(i, filter.value!)) : []);
  const kinds = $derived(
    [Kind.KindRunning, Kind.KindStopped, Kind.KindImpaired]
      .map((kind) => ({ kind, count: all.filter((i) => isOfKind(i, kind)).length }))
      .filter(({ kind, count }) => count || filter.value?.kinds?.includes(kind)),
  );

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "instance" ? route.instance : "";
  });
  const routeOf = (i: Instance): Route => ({ stageId: stage.id, view: "instance", instance: i.id, name: i.label });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (i) => i.id, routeOf);

  function toggle(kind: Kind) {
    const old = filter.value!.kinds ?? [];
    filter.change({ kinds: old.includes(kind) ? old.filter((other) => other !== kind) : [...old, kind] });
  }

  function refresh() {
    instances.refresh();
    if (running.length) load.refresh();
  }
</script>

<div class="view">
  <ViewHeader {stage} title="EC2">
    {#if instances.value}<span class="muted">{t("instances.count", { count: number(all.length) })}</span>{/if}
    {#snippet actions()}
      {#if instances.updated}<span class="muted">{t("list.updated", { time: instances.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={instances.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if instances.error}<Problem error={instances.error} retry={() => instances.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if instances.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.kinds?.length} onclick={() => filter.change({ kinds: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each kinds as { kind, count } (kind)}
          <Pill pressed={!!filter.value.kinds?.includes(kind)} onclick={() => toggle(kind)}>{t(`instances.kind.${kind as "running"}`)} {number(count)}</Pill>
        {/each}
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("instances.search")}
          aria-label={t("instances.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`instances|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="state">{t("executions.status")}</th>
              <th class="checks">{t("checks.title")}</th>
              <th class="type">{t("instance.type")}</th>
              <th class="number cpu">CPU</th>
              <th class="ip wide">{t("instance.ip")}</th>
              <th class="id wide">{t("instance.id")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible.slice(0, limit) as i (i.id)}
              {const cpu = $derived(load.value?.[i.id])}
              <tr
                class={{ selected: i.id === beside.marked }}
                onclick={() => beside.choose(i)}
                oncontextmenu={(e) => offerPlaces(e, routeOf(i))}
                {@attach i.id === beside.marked && follow}
              >
                <td title={i.name ? `${i.name}, ${i.id}` : i.id}><button type="button" aria-pressed={i.id === beside.marked}><Icon name="server" size={13} /><span>{i.name || i.id}</span>{#if i.name && i.label !== i.name}<small class="muted narrow">…{i.id.slice(-4)}</small>{/if}</button></td>
                <td><StatusLabel status="instance.{i.state}" /></td>
                <td><CheckSummary checks={i.checks} error={i.state === "running" ? instances.value.checksError : ""} /></td>
                <td title={i.type}>{i.type}</td>
                <td class="number">
                  {#if i.state !== "running"}
                    <span class="muted">–</span>
                  {:else if cpu !== undefined}
                    {percent(cpu)}
                  {:else if load.error}
                    <span class="muted" title={load.error}>–</span>
                  {:else}
                    <span class="muted">{load.value ? "–" : "…"}</span>
                  {/if}
                </td>
                <td class="wide">{i.privateIp || i.publicIp}</td>
                <td class="mono wide" title={i.id}>{shortId(i.id)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}
          <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "instances.none")}</p>
        {/if}
      </div>
    </div>
  {:else if !instances.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .state {
    width: 128px;
  }
  .checks {
    width: 104px;
  }
  .type {
    width: 116px;
  }
  .cpu {
    width: 62px;
  }
  .ip {
    width: 130px;
  }
  .id {
    width: 130px;
  }
  .number {
    padding-right: 10px;
    text-align: right;
  }
  .mono {
    font-family: var(--mono);
    font-size: 12px;
  }
  td button {
    max-width: 100%;
  }
  td button span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .narrow {
    display: none;
    font-weight: 400;
  }
  tr.selected {
    background: var(--selected);
  }
  /* Next to an instance, there is only room for the most important columns. */
  @container (width < 760px) {
    .wide {
      display: none;
    }
    /* The column with the ID is missing, and others may have the same name. */
    .narrow {
      display: inline;
    }
    .state {
      width: 108px;
    }
    .checks {
      width: 90px;
    }
    .type {
      width: 100px;
    }
  }
</style>
