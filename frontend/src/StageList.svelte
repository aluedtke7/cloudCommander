<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import Icon from "./lib/Icon.svelte";
  import { favourites } from "./lib/favourites.svelte";
  import { drag } from "./lib/drag.svelte";
  import type { Route } from "./lib/navigation.svelte";
  import { offerPlaces } from "./lib/placeMenu";
  import { t } from "./lib/preferences.svelte";
  import { iconOf, resourceOf, routeTo, serviceOf } from "./lib/routes";
  import { services } from "./lib/services";
  import { SidebarResources } from "./lib/sidebarResources.svelte";
  import { stages } from "./lib/stages.svelte";
  import StageStatus from "./lib/StageStatus.svelte";
  import StageTag from "./lib/StageTag.svelte";
  import { describeRoute } from "./lib/tabs";
  import OwnList from "./OwnList.svelte";
  import { workspace } from "./lib/workspace.svelte";

  const press = (route: Route, e: PointerEvent) => drag.press(() => ({ views: { view: route }, description: describeRoute(route) }), e);

  let { current }: { current: Route | undefined } = $props();

  const go = (route: Route) => workspace.tab.pane.navigation.go(route);
  /** Stages may have been removed since. */
  const known = $derived(
    favourites.all.flatMap(({ stageId, resource }) => {
      const stage = stages.views.find((v) => v.stage.id === stageId)?.stage;
      return stage ? [{ stage, resource, route: routeTo(stageId, resource) }] : [];
    }),
  );
  const resource = $derived(resourceOf(current));
  const isCurrent = (route: Route) => route.stageId === current?.stageId && !!resource && resource.id === resourceOf(route)?.id;
  const favouritesPlace = "|favourites";
  const stagesPlace = "|stages";
  /** Whether a list is open. Those that begin closed are remembered once they are open. */
  const isOpen = (place: string, closed = false) => workspace.folded.includes(place) === closed;
  /** Marks one place only: the favourite, or else the resource, or else its service, or else its stage. A closed list shows none. */
  const atFavourite = $derived(isOpen(favouritesPlace) && known.some(({ route }) => isCurrent(route)));

  const resources = new SidebarResources();
  $effect(() => {
    const signedIn = stages.views.filter((v) => v.status.state === State.StateSignedIn).map((v) => v.stage);
    untrack(() => resources.show(signedIn));
  });
  // Go keeps the names for 5 minutes, asking more often would not find new ones.
  const refreshing = setInterval(() => document.hidden || resources.refresh(), 6 * 60_000);
  onDestroy(() => {
    clearInterval(refreshing);
    resources.show([]);
  });
</script>

{#snippet fold(place: string, name: string, open: boolean)}
  {const action = $derived(t(open ? "shell.fold" : "shell.unfold", { name }))}
  <button type="button" class="fold" aria-expanded={open} aria-label={action} title={action} onclick={() => workspace.toggleFolded(place)}>
    <Icon name={open ? "down" : "right"} size={11} />
  </button>
{/snippet}

{#if known.length}
  {const open = $derived(isOpen(favouritesPlace))}
  <section>
    <div class="foldable"><h2>{t("shell.favourites")}</h2>{@render fold(favouritesPlace, t("shell.favourites"), open)}</div>
    {#each open ? known : [] as { stage, resource, route } (`${stage.id}|${resource.kind}|${resource.id}`)}
      <button type="button" class="favourite" title={resource.name} aria-current={isCurrent(route) && "page"} onclick={() => go(route)} oncontextmenu={(e) => offerPlaces(e, route)} onpointerdown={(e) => press(route, e)}>
        <Icon name={iconOf(route)} /><span>{resource.name}</span><StageTag {stage} brief />
      </button>
    {/each}
  </section>
{/if}
<OwnList {current} />
{const stagesOpen = $derived(isOpen(stagesPlace))}
<div class="foldable"><h2>{t("shell.stages")}</h2>{@render fold(stagesPlace, t("shell.stages"), stagesOpen)}</div>
{#each stagesOpen ? stages.views : [] as { stage, status } (stage.id)}
  {const here = $derived(stage.id === current?.stageId)}
  {const stagePlace = $derived(`${stage.id}|`)}
  {const stageOpen = $derived(isOpen(stagePlace))}
  <div class="foldable">
    <button
      type="button"
      class="stage"
      aria-current={here && (current?.view === "stage" || (!stageOpen && !atFavourite)) && "page"}
      onclick={() => go({ stageId: stage.id, view: "stage" })}
      oncontextmenu={(e) => offerPlaces(e, { stageId: stage.id, view: "stage" })}
      onpointerdown={(e) => press({ stageId: stage.id, view: "stage" }, e)}
    >
      <StageTag {stage} />
      {#if status.state !== State.StateSignedIn}<StageStatus {status} />{/if}
    </button>
    {@render fold(stagePlace, stage.name, stageOpen)}
  </div>
  <div class="services">
    {#each stageOpen ? services : [] as { service, view, label, kind, closed } (view)}
      {const list = $derived(resources.of(stage, kind))}
      {const place = $derived(`${stage.id}|${service}`)}
      {const open = $derived(isOpen(place, closed))}
      {const children = $derived(((open && list?.value) || []).map((r) => ({ name: r.name, route: routeTo(stage.id, r) })))}
      <div class="foldable">
        <button
          type="button"
          aria-current={here && !atFavourite && serviceOf(current?.view) === service && !children.some(({ route }) => isCurrent(route)) && "page"}
          onclick={() => go({ stageId: stage.id, view })}
          oncontextmenu={(e) => offerPlaces(e, { stageId: stage.id, view })}
          onpointerdown={(e) => press({ stageId: stage.id, view }, e)}
        >
          <Icon name={iconOf({ stageId: stage.id, view })} />{label}
        </button>
        {#if list?.value?.length}{@render fold(place, label, open)}{/if}
      </div>
      {#each children as { name, route } (name)}
        <button
          type="button"
          class="resource"
          title={name}
          aria-current={!atFavourite && isCurrent(route) && "page"}
          onclick={() => go(route)}
          oncontextmenu={(e) => offerPlaces(e, route)}
          onpointerdown={(e) => press(route, e)}
        >
          <span>{name}</span>
        </button>
      {/each}
      {#if list?.error && !list.value}<p class="resource" title={list.error}>{t("shell.unreadable")}</p>{/if}
    {/each}
  </div>
{:else}
  {#if stagesOpen}<p>{t("shell.noStages")}</p>{/if}
{/each}

<style>
  h2 {
    padding: 0 10px 4px;
    font-size: 11px;
    font-weight: 600;
    color: var(--muted);
  }
  p {
    padding: 0 10px;
    color: var(--muted);
  }
  button {
    width: 100%;
    padding: 6px 10px;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
    border: 0;
    border-radius: var(--radius);
    background: transparent;
    text-align: left;
  }
  /* The list cuts what is outside of it. */
  button:focus-visible {
    outline-offset: -2px;
  }
  /* Indented, so it is clear which stage a service belongs to. */
  .services {
    margin: 0 0 8px 16px;
  }
  .services button {
    flex-direction: row;
    align-items: center;
    gap: 9px;
  }
  .favourite {
    flex-direction: row;
    align-items: center;
    gap: 9px;
  }
  .foldable {
    position: relative;
  }
  /* Over the end of the entry, so that this is as wide as all others. */
  .foldable .fold {
    position: absolute;
    inset: 0 0 0 auto;
    width: 28px;
    padding: 0;
    justify-content: center;
    color: var(--muted);
  }
  /* Below the name of the service, next to its icon. */
  .services .resource {
    padding: 4px 10px 4px 34px;
    font-size: 12px;
  }
  .resource span,
  .favourite span {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  section {
    margin-bottom: 12px;
  }
  /* Its name must not reach below the button that closes it. */
  .stage {
    padding-right: 28px;
  }
  button:hover,
  button[aria-current="page"] {
    background: var(--selected);
  }
</style>
