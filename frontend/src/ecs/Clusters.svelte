<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type ClusterInfo } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import { searchOf } from "../lib/searches.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import EcsLists from "./EcsLists.svelte";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const search = searchOf(stage.id, "clusters");
  const clusters = new Loader<ClusterInfo[] | null>();
  const visible = $derived((clusters.value ?? []).filter((c) => search.matches(c.name)));
  const load = () => clusters.load(Service.Clusters(stage.id), true);
  untrack(load);
  onDestroy(() => {
    clusters.cancel();
    beside.stop();
  });

  const routeOf = (c: ClusterInfo): Route => ({ stageId: stage.id, view: "cluster", cluster: c.arn });
  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "cluster" ? route.cluster : "";
  });
  const beside = new BesideList(pane, () => shown, () => visible, (c) => c.arn, routeOf);
</script>

<div class="view">
  <ViewHeader {stage} title="ECS">
    {#snippet actions()}
      <Button onclick={load} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if clusters.error}<Problem error={clusters.error} retry={load} />{/if}
  <div class="panel">
    <div class="bar">
      <EcsLists stageId={stage.id} shown="clusters" count={clusters.value ? visible.length : undefined} />
      <input class="control search" type="search" aria-label={t("clusters.search")} placeholder={t("clusters.search")} bind:value={search.text} />
    </div>
    <div class="scroll" {@attach rowKeys(`clusters|${stage.id}`, beside.step)}>
      <table>
        <thead>
          <tr>
            <th>{t("clusters.name")}</th>
            <th class="number">Services</th>
            <th class="number">{t("clusters.running")}</th>
            <th class="number wide">{t("clusters.pending")}</th>
          </tr>
        </thead>
        <tbody>
          {#each visible as c (c.arn)}
            <tr class={{ selected: c.arn === beside.marked }} onclick={() => beside.choose(c)} oncontextmenu={(e) => offerPlaces(e, routeOf(c))} {@attach c.arn === beside.marked && follow}>
              <td>
                <button type="button" aria-pressed={c.arn === beside.marked}><Icon name="box" />{c.name}</button>
              </td>
              <td>{number(c.services)}</td>
              <td>{number(c.running)}</td>
              <td class="wide">{number(c.pending)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
      {#if !clusters.value && !clusters.error}
        <p role="status">{t("list.loading")}</p>
      {:else if clusters.value && !visible.length}
        <p>{t(clusters.value.length ? "list.noMatch" : "clusters.none")}</p>
      {/if}
    </div>
  </div>
</div>

<style>
  .panel {
    container-type: inline-size;
  }
  tr.selected {
    background: var(--selected);
  }
  .number {
    width: 130px;
  }
  /* Next to a cluster, there is only room for the most important columns. */
  @container (width < 600px) {
    .wide {
      display: none;
    }
    .number {
      width: 100px;
    }
  }
</style>
