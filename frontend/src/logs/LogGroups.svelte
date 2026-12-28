<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Group } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/logs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { bytes } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import { searchOf } from "../lib/searches.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";

  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  const pane = usePane();
  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const search = searchOf(stage.id, "logGroups");
  let limit = $state(step);
  const groups = new Loader<Group[] | null>();
  const visible = $derived((groups.value ?? []).filter((g) => search.matches(g.name)));
  const load = () => groups.load(Service.Groups(stage.id), true);
  untrack(load);
  onDestroy(() => {
    groups.cancel();
    beside.stop();
  });

  const routeOf = (g: Group): Route => ({ stageId: stage.id, view: "logGroup", group: g.name });
  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "logGroup" ? route.group : "";
  });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (g) => g.name, routeOf);
</script>

<div class="view">
  <ViewHeader {stage} title="CloudWatch Logs">
    {#snippet actions()}
      <Button disabled={groups.loading} onclick={load} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if groups.error}<Problem error={groups.error} retry={load} />{/if}
  <div class="panel">
    <div class="bar">
      <input class="control search" type="search" aria-label={t("groups.search")} placeholder={t("groups.search")} bind:value={search.text} />
      {#if groups.value}<span>{t("groups.count", { count: number(visible.length) })}</span>{/if}
    </div>
    <div class="scroll" {@attach rowKeys(`logGroups|${stage.id}`, beside.step)}>
      <table>
        <thead>
          <tr>
            <th>{t("groups.name")}</th>
            <th class="number">{t("groups.kept")}</th>
            <th class="number">{t("groups.size")}</th>
          </tr>
        </thead>
        <tbody>
          {#each visible.slice(0, limit) as g (g.name)}
            <tr class={{ selected: g.name === beside.marked }} onclick={() => beside.choose(g)} oncontextmenu={(e) => offerPlaces(e, routeOf(g))} {@attach g.name === beside.marked && follow}>
              <td title={g.name}>
                <button type="button" aria-pressed={g.name === beside.marked}><Icon name="lines" />{g.name}</button>
              </td>
              <td>{g.days ? t("groups.days", { count: number(g.days) }) : t("groups.forever")}</td>
              <td>{bytes(g.bytes, preferences.view.activeLanguage)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
      {#if visible.length > limit}
        <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
      {:else if !groups.value && !groups.error}
        <p role="status">{t("list.loading")}</p>
      {:else if groups.value && !visible.length}
        <p>{t(groups.value.length ? "list.noMatch" : "groups.none")}</p>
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
  @container (width < 600px) {
    .number {
      width: 92px;
    }
  }
</style>
