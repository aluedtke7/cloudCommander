<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";

  /** Lists the dashboards that a stage has in CloudWatch. */
  let { stage }: { stage: Stage } = $props();

  const pane = usePane();
  const entries = new Polled(
    () => Service.List(stage.id),
    () => 300_000,
  );
  untrack(() => entries.refresh());
  onDestroy(() => {
    entries.stop();
    beside.stop();
  });

  const routeOf = (name: string): Route => ({ stageId: stage.id, view: "dashboard", dashboard: name });
  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "dashboard" ? route.dashboard : "";
  });
  const beside = new BesideList(pane, () => shown, () => (entries.value ?? []).map((e) => e.name), (name) => name, routeOf);
</script>

<div class="view">
  <ViewHeader {stage} title="Dashboards">
    {#if entries.value}<span class="muted">{t("dashboards.count", { count: number(entries.value.length) })}</span>{/if}
    {#snippet actions()}
      <Button disabled={entries.loading} onclick={() => entries.refresh()} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if entries.error}<Problem error={entries.error} retry={() => entries.refresh()} />{/if}
  {#if entries.value}
    <div class="panel">
      <div class="scroll" {@attach rowKeys(`dashboards|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="modified">{t("function.modified")}</th>
            </tr>
          </thead>
          <tbody>
            {#each entries.value as { name, modified } (name)}
              <tr class={{ selected: name === beside.marked }} onclick={() => beside.choose(name)} oncontextmenu={(e) => offerPlaces(e, routeOf(name))} {@attach name === beside.marked && follow}>
                <td title={name}><button type="button" aria-pressed={name === beside.marked}><Icon name="dashboard" size={13} />{name}</button></td>
                <td>{modified ? dateTime(new Date(modified), preferences.view.activeLanguage) : ""}</td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if !entries.value.length}<p>{t("dashboards.none")}</p>{/if}
      </div>
    </div>
  {:else if !entries.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  tr.selected {
    background: var(--selected);
  }
  .modified {
    width: 160px;
  }
</style>
