<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type ClusterInfo } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { useNavigation } from "../lib/workspace.svelte";

  const navigation = useNavigation();
  let { stage }: { stage: Stage } = $props();

  let search = $state("");
  const clusters = new Loader<ClusterInfo[] | null>();
  const visible = $derived((clusters.value ?? []).filter((c) => c.name.toLowerCase().includes(search.trim().toLowerCase())));
  const load = () => clusters.load(Service.Clusters(stage.id), true);
  untrack(load);
  onDestroy(() => clusters.cancel());

  const routeOf = (c: ClusterInfo): Route => ({ stageId: stage.id, view: "cluster", cluster: c.arn });
  const open = (c: ClusterInfo) => navigation.go(routeOf(c));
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
      <input class="control search" type="search" aria-label={t("clusters.search")} placeholder={t("clusters.search")} bind:value={search} />
      {#if clusters.value}<span>{t("clusters.count", { count: number(visible.length) })}</span>{/if}
    </div>
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th>{t("clusters.name")}</th>
            <th class="number">Services</th>
            <th class="number">{t("clusters.running")}</th>
            <th class="number">{t("clusters.pending")}</th>
          </tr>
        </thead>
        <tbody>
          {#each visible as c (c.arn)}
            <tr onclick={() => open(c)} oncontextmenu={(e) => offerPlaces(e, routeOf(c))}>
              <td>
                <button type="button" onclick={(e) => (e.stopPropagation(), open(c))}><Icon name="box" />{c.name}</button>
              </td>
              <td>{number(c.services)}</td>
              <td>{number(c.running)}</td>
              <td>{number(c.pending)}</td>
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
  .number {
    width: 130px;
  }
</style>
