<script lang="ts">
  import { ownDashboards } from "./dashboards/own.svelte";
  import { drag } from "./lib/drag.svelte";
  import { errorText } from "./lib/format";
  import Icon from "./lib/Icon.svelte";
  import type { Route } from "./lib/navigation.svelte";
  import { offerPlaces } from "./lib/placeMenu";
  import { t } from "./lib/preferences.svelte";
  import { describeRoute } from "./lib/tabs";
  import { workspace } from "./lib/workspace.svelte";

  /** Lists the dashboards of the user in the sidebar. */
  let { current }: { current: Route | undefined } = $props();

  const routeOf = (id: string): Route => ({ stageId: "", view: "ownDashboard", dashboard: id });
  const go = (id: string) => workspace.tab.pane.navigation.go(routeOf(id));
  let error = $state("");

  async function create() {
    error = "";
    try {
      go(await ownDashboards.create(t("own.new")));
    } catch (e) {
      error = errorText(e);
    }
  }
</script>

<section>
  <div>
    <h2>{t("own.list")}</h2>
    <button type="button" class="new" aria-label={t("own.create")} title={t("own.create")} onclick={create}><Icon name="plus" size={12} /></button>
  </div>
  {#each ownDashboards.all as { id, name } (id)}
    <button
      type="button"
      class="entry"
      title={name}
      aria-current={current?.view === "ownDashboard" && current.dashboard === id && "page"}
      onclick={() => go(id)}
      oncontextmenu={(e) => offerPlaces(e, routeOf(id))}
      onpointerdown={(e) => drag.press(() => ({ views: { view: routeOf(id) }, description: describeRoute(routeOf(id)) }), e)}
    >
      <Icon name="dashboard" /><span>{name}</span>
    </button>
  {/each}
  {#if error}<p role="alert">{error}</p>{/if}
</section>

<style>
  div {
    padding: 0 4px 4px 10px;
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  section {
    margin-bottom: 12px;
  }
  :global(.favourite) + section {
    margin-top: 12px;
  }
  h2 {
    font-size: 11px;
    font-weight: 600;
    color: var(--muted);
  }
  button {
    border: 0;
    border-radius: var(--radius);
    background: transparent;
  }
  .new {
    width: 22px;
    height: 20px;
    padding: 0;
    display: grid;
    place-items: center;
    color: var(--muted);
  }
  .entry {
    width: 100%;
    padding: 6px 10px;
    display: flex;
    align-items: center;
    gap: 9px;
    text-align: left;
  }
  .entry span {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  button:hover,
  button[aria-current="page"] {
    background: var(--selected);
  }
  button:focus-visible {
    outline-offset: -2px;
  }
  p {
    padding: 0 10px 8px;
    color: var(--bad);
    overflow-wrap: anywhere;
  }
</style>
