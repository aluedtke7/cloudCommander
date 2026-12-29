<script lang="ts">
  import type { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy, onMount } from "svelte";
  import { Service as Catalog } from "../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import type { Stage } from "../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { favourites } from "./lib/favourites.svelte";
  import Icon from "./lib/Icon.svelte";
  import { kindOf } from "./lib/kinds";
  import type { Route } from "./lib/navigation.svelte";
  import { t } from "./lib/preferences.svelte";
  import { withKeys } from "./lib/shortcuts";
  import { iconOf, resourceOf, routeTo, titleOf } from "./lib/routes";
  import { stages } from "./lib/stages.svelte";
  import StageTag from "./lib/StageTag.svelte";
  import { visited } from "./lib/visited.svelte";
  import { workspace, type Pane } from "./lib/workspace.svelte";

  /** Asks what a new view should show. */
  let { pane }: { pane: Pane } = $props();

  type Entry = { route: Route; stage: Stage; name: string; note: string };

  const mostRecent = 5;
  const known = $derived(new Map(stages.views.map((v) => [v.stage.id, v.stage])));
  const origin = $derived(pane.origin?.navigation.current);

  /** The same resource in other stages. */
  let counterparts = $state.raw<Route[]>([]);
  const calls: CancellablePromise<unknown>[] = [];
  onMount(() => {
    const resource = resourceOf(origin);
    if (!resource) return;
    for (const { stage, status } of stages.views) {
      if (stage.id === origin?.stageId || status.state !== State.StateSignedIn) continue;
      const call = Catalog.Counterpart(stage.id, resource);
      calls.push(call);
      call.then(
        (match) => match.found && (counterparts = [...counterparts, routeTo(stage.id, match.resource)]),
        () => {}, // this is a suggestion only
      );
    }
  });
  onDestroy(() => calls.forEach((call) => call.cancel()));

  function entry(route: Route, note = kindOf(route)): Entry[] {
    const stage = known.get(route.stageId);
    return stage ? [{ route, stage, name: titleOf(route) || t("shell.overview"), note }] : [];
  }

  const suggested = $derived([
    ...counterparts.flatMap((route) => entry(route, t("chooser.same", { stage: known.get(route.stageId)?.name ?? "" }))),
    ...(origin ? entry(origin, t("chooser.again")) : []),
  ]);
  const favourite = $derived(favourites.all.flatMap((f) => entry(routeTo(f.stageId, f.resource))));
  const recent = $derived.by(() => {
    const above = new Set([...suggested, ...favourite].map((e) => JSON.stringify(e.route)));
    return visited.all.filter((r) => kindOf(r) && !above.has(JSON.stringify(r))).flatMap((r) => entry(r)).slice(0, mostRecent);
  });
  const groups = $derived(
    [
      { title: t("chooser.suggested"), entries: suggested },
      { title: t("shell.favourites"), entries: favourite },
      { title: t("chooser.recent"), entries: recent },
    ].filter((group) => group.entries.length),
  );

  function focus(element: HTMLElement) {
    element.focus();
  }
</script>

<div class="chooser">
  <div class="content">
    <h1>{t("chooser.title")}</h1>
    <button type="button" class="find" title={withKeys(t("search.title"), "search")} onclick={() => (workspace.searching = true)} {@attach focus}>
      <Icon name="search" />{t("search.hint")}
    </button>
    {#each groups as { title, entries } (title)}
      <h2>{title}</h2>
      {#each entries as { route, stage, name, note } (JSON.stringify(route))}
        <button type="button" title={name} onclick={() => pane.navigation.go(route)}>
          <Icon name={iconOf(route)} /><strong>{name}</strong><span class="muted">{note}</span><StageTag {stage} brief />
        </button>
      {/each}
    {/each}
    <p>{t("chooser.sidebar")}</p>
  </div>
</div>

<style>
  .chooser {
    flex: 1;
    min-height: 0;
    padding: 20px;
    overflow: auto;
  }
  .content {
    max-width: 440px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
  }
  h1 {
    margin-bottom: 10px;
    font-size: 15px;
  }
  h2 {
    padding: 12px 10px 4px;
    color: var(--muted);
    font-size: 11px;
    font-weight: 600;
  }
  button {
    min-height: 32px;
    padding: 0 10px;
    display: flex;
    align-items: center;
    gap: 9px;
    border: 0;
    border-radius: var(--radius);
    background: transparent;
    text-align: left;
    white-space: nowrap;
  }
  button:hover {
    background: var(--selected);
  }
  button > :global(svg) {
    flex: none;
    color: var(--accent);
  }
  strong {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .muted {
    flex: 1;
  }
  .find {
    border: 1px solid var(--line);
    border-radius: var(--radius-control);
    background: var(--field);
    color: var(--muted);
  }
  p {
    padding: 14px 10px 0;
    color: var(--muted);
  }
</style>
