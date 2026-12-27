<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind } from "../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import Icon from "./lib/Icon.svelte";
  import { favourites } from "./lib/favourites.svelte";
  import { drag } from "./lib/drag.svelte";
  import type { Route } from "./lib/navigation.svelte";
  import { offerPlaces } from "./lib/placeMenu";
  import { t } from "./lib/preferences.svelte";
  import { iconOf, resourceOf, routeTo, serviceOf } from "./lib/routes";
  import { SidebarResources } from "./lib/sidebarResources.svelte";
  import { stages } from "./lib/stages.svelte";
  import StageStatus from "./lib/StageStatus.svelte";
  import StageTag from "./lib/StageTag.svelte";
  import { describeRoute } from "./lib/tabs";
  import { workspace } from "./lib/workspace.svelte";

  const press = (route: Route, e: PointerEvent) => drag.press(() => ({ views: { view: route }, description: describeRoute(route) }), e);

  let { current }: { current: Route | undefined } = $props();

  const go = (route: Route) => workspace.tab.pane.navigation.go(route);
  const services = [
    { service: "stepfunctions", view: "stateMachines", label: "Step Functions", kind: Kind.StateMachine, closed: false },
    { service: "ecs", view: "clusters", label: "ECS", kind: Kind.Cluster, closed: false },
    // There are often very many functions and repositories.
    { service: "lambda", view: "functions", label: "Lambda", kind: Kind.Function, closed: true },
    { service: "ecr", view: "repositories", label: "ECR", kind: Kind.Repository, closed: true },
    { service: "logs", view: "logGroups", label: "CloudWatch Logs", kind: undefined, closed: false },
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
  /** Marks one place only: the favourite, or else the resource, or else its service. */
  const atFavourite = $derived(known.some(({ route }) => isCurrent(route)));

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
    {#each services as { service, view, label, kind, closed } (view)}
      {const list = $derived(resources.of(stage, kind))}
      {const place = $derived(`${stage.id}|${service}`)}
      {const open = $derived(workspace.folded.includes(place) === closed)}
      {const children = $derived(((open && list?.value) || []).map((r) => ({ name: r.name, route: routeTo(stage.id, r) })))}
      <div class="service">
        <button
          type="button"
          aria-current={here && !atFavourite && serviceOf(current?.view) === service && !children.some(({ route }) => isCurrent(route)) && "page"}
          onclick={() => go({ stageId: stage.id, view })}
          oncontextmenu={(e) => offerPlaces(e, { stageId: stage.id, view })}
          onpointerdown={(e) => press({ stageId: stage.id, view }, e)}
        >
          <Icon name={iconOf({ stageId: stage.id, view })} />{label}
        </button>
        {#if list?.value?.length}
          {const action = $derived(t(open ? "shell.fold" : "shell.unfold", { name: label }))}
          <button type="button" class="fold" aria-expanded={open} aria-label={action} title={action} onclick={() => workspace.toggleFolded(place)}>
            <Icon name={open ? "down" : "right"} size={11} />
          </button>
        {/if}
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
  .service {
    position: relative;
  }
  /* Over the end of the entry, so that this is as wide as all others. */
  .service .fold {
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
  .favourite + h2 {
    padding-top: 12px;
  }
  button:hover,
  button[aria-current="page"] {
    background: var(--selected);
  }
</style>
