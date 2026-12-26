<script lang="ts">
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import Icon from "./lib/Icon.svelte";
  import { favourites } from "./lib/favourites.svelte";
  import { drag } from "./lib/drag.svelte";
  import type { Route } from "./lib/navigation.svelte";
  import { offerPlaces } from "./lib/placeMenu";
  import { t } from "./lib/preferences.svelte";
  import { iconOf, resourceOf, routeTo, serviceOf } from "./lib/routes";
  import { stages } from "./lib/stages.svelte";
  import StageStatus from "./lib/StageStatus.svelte";
  import StageTag from "./lib/StageTag.svelte";
  import { describeRoute } from "./lib/tabs";
  import { workspace } from "./lib/workspace.svelte";

  const press = (route: Route, e: PointerEvent) => drag.press(() => ({ views: { view: route }, description: describeRoute(route) }), e);

  let { current }: { current: Route | undefined } = $props();

  const go = (route: Route) => workspace.tab.pane.navigation.go(route);
  const services = [
    { service: "stepfunctions", view: "stateMachines", label: "Step Functions" },
    { service: "ecs", view: "clusters", label: "ECS" },
    { service: "logs", view: "logGroups", label: "CloudWatch Logs" },
  ] as const;
  /** Stages may have been removed since. */
  const known = $derived(
    favourites.all.flatMap(({ stageId, resource }) => {
      const stage = stages.views.find((v) => v.stage.id === stageId)?.stage;
      return stage ? [{ stage, resource, route: routeTo(stageId, resource) }] : [];
    }),
  );
  const resource = $derived(resourceOf(current));
  const isCurrent = (route: Route) => route.stageId === current?.stageId && !!resource && resource.id === resourceOf(route)?.id;
  /** Marks one place only: the favourite, or else the service. */
  const atFavourite = $derived(known.some(({ route }) => isCurrent(route)));
</script>

{#if known.length}
  <h2>{t("shell.favourites")}</h2>
  {#each known as { stage, resource, route } (`${stage.id}|${resource.kind}|${resource.id}`)}
    <button type="button" class="favourite" title={resource.name} aria-current={isCurrent(route) && "page"} onclick={() => go(route)} oncontextmenu={(e) => offerPlaces(e, route)} onpointerdown={(e) => press(route, e)}>
      <Icon name={iconOf(route)} /><span>{resource.name}</span><StageTag {stage} brief />
    </button>
  {/each}
{/if}
<h2>{t("shell.stages")}</h2>
{#each stages.views as { stage, status } (stage.id)}
  {const here = $derived(stage.id === current?.stageId)}
  <button
    type="button"
    aria-current={here && current?.view === "stage" && "page"}
    onclick={() => go({ stageId: stage.id, view: "stage" })}
    oncontextmenu={(e) => offerPlaces(e, { stageId: stage.id, view: "stage" })}
    onpointerdown={(e) => press({ stageId: stage.id, view: "stage" }, e)}
  >
    <StageTag {stage} />
    {#if status.state !== State.StateSignedIn}<StageStatus {status} />{/if}
  </button>
  <div class="services">
    {#each services as { service, view, label } (view)}
      <button
        type="button"
        aria-current={here && !atFavourite && serviceOf(current?.view) === service && "page"}
        onclick={() => go({ stageId: stage.id, view })}
        oncontextmenu={(e) => offerPlaces(e, { stageId: stage.id, view })}
        onpointerdown={(e) => press({ stageId: stage.id, view }, e)}
      >
        <Icon name={iconOf({ stageId: stage.id, view })} />{label}
      </button>
    {/each}
  </div>
{:else}
  <p>{t("shell.noStages")}</p>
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
  .favourite span {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .favourite + h2 {
    padding-top: 12px;
  }
  button:hover,
  button[aria-current="page"] {
    background: var(--selected);
  }
</style>
