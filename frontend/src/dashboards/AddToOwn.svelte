<script lang="ts">
  import { Service, TileKind, TileView, type Widget } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { errorText } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { t } from "../lib/preferences.svelte";
  import { ownDashboards } from "./own.svelte";

  /** Puts a widget into a dashboard of the user. */
  let { stage, widget }: { stage: Stage; widget: Widget } = $props();

  let menu: HTMLDetailsElement;
  let error = $state("");
  const tile = $derived({ id: "", kind: TileKind.TileWidget, stages: [stage.id], resource: null, metric: "", view: TileView.ViewChart, width: widget.width > 8 ? 2 : 1, widget });

  async function add(id: string | undefined) {
    error = "";
    try {
      if (id) await Service.AddTile(id, tile);
      else await ownDashboards.create(t("own.new"), [tile]);
      menu.open = false;
    } catch (e) {
      error = errorText(e);
    }
  }
</script>

<svelte:window onpointerdown={(e) => menu?.open && !menu.contains(e.target as Node) && (menu.open = false)} />

<details bind:this={menu}>
  <summary aria-label={t("own.add")} title={t("own.add")}><Icon name="plus" size={13} /></summary>
  <div class="menu">
    <span class="muted">{t("own.add")}</span>
    {#each ownDashboards.all as { id, name } (id)}<button type="button" onclick={() => add(id)}><Icon name="dashboard" size={13} />{name}</button>{/each}
    <button type="button" onclick={() => add(undefined)}><Icon name="plus" size={13} />{t("own.create")}</button>
    {#if error}<span class="problem" role="alert">{error}</span>{/if}
  </div>
</details>

<style>
  details {
    position: relative;
  }
  summary {
    width: 24px;
    height: 24px;
    display: grid;
    place-items: center;
    border-radius: var(--radius-control);
    list-style: none;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary:hover {
    background: var(--selected);
  }
  .menu {
    position: absolute;
    z-index: 5;
    top: 28px;
    right: 0;
    width: 240px;
    padding: 8px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    border: 1px solid var(--line);
    border-radius: var(--radius);
    background: var(--bg);
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.18);
    white-space: normal;
  }
  .menu > * {
    padding: 5px 8px;
  }
  button {
    display: flex;
    align-items: center;
    gap: 7px;
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
    text-align: left;
    overflow-wrap: anywhere;
  }
  button:hover {
    background: var(--selected);
  }
  .problem {
    color: var(--bad);
    overflow-wrap: anywhere;
  }
</style>
