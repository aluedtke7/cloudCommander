<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Group } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/logs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { bytes } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { useNavigation } from "../lib/workspace.svelte";

  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  const navigation = useNavigation();
  let search = $state("");
  let limit = $state(step);
  const groups = new Loader<Group[] | null>();
  const visible = $derived((groups.value ?? []).filter((g) => g.name.toLowerCase().includes(search.trim().toLowerCase())));
  const load = () => groups.load(Service.Groups(stage.id), true);
  untrack(load);
  onDestroy(() => groups.cancel());

  const routeOf = (g: Group): Route => ({ stageId: stage.id, view: "logGroup", group: g.name });
  const open = (g: Group) => navigation.go(routeOf(g));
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
      <input class="control search" type="search" aria-label={t("groups.search")} placeholder={t("groups.search")} bind:value={search} />
      {#if groups.value}<span>{t("groups.count", { count: number(visible.length) })}</span>{/if}
    </div>
    <div class="scroll">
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
            <tr onclick={() => open(g)} oncontextmenu={(e) => offerPlaces(e, routeOf(g))}>
              <td title={g.name}>
                <button type="button" onclick={(e) => (e.stopPropagation(), open(g))}><Icon name="lines" />{g.name}</button>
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
  .number {
    width: 130px;
  }
</style>
