<script lang="ts">
  import { System, type CancellablePromise } from "@wailsio/runtime";
  import { onDestroy, onMount, untrack } from "svelte";
  import { Kind, Service as Catalog, type Resource } from "../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import type { Stage } from "../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { Service as StepFunctions } from "../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { errorText, executionName } from "./lib/format";
  import Icon, { type IconName } from "./lib/Icon.svelte";
  import { kindOfResource } from "./lib/kinds";
  import { number } from "./lib/localized";
  import type { Route } from "./lib/navigation.svelte";
  import Pill from "./lib/Pill.svelte";
  import { offerPlaces } from "./lib/placeMenu";
  import { t } from "./lib/preferences.svelte";
  import { iconOf, routeTo } from "./lib/routes";
  import { findResources, highlight, readExecutionId, type Found, type Hit } from "./lib/search";
  import { favourites } from "./lib/favourites.svelte";
  import { stages } from "./lib/stages.svelte";
  import { typingPause } from "./stepfunctions/list.svelte";
  import StageTag from "./lib/StageTag.svelte";
  import { bestTabs } from "./lib/tabList";
  import { entryOf } from "./lib/tabs";
  import { openWindow, workspace, type Tab } from "./lib/workspace.svelte";

  /** Finds resources by name in all stages, and executions by their ID. */
  let { onclose }: { onclose: () => void } = $props();

  type Row = { key: string; heading?: string; icon: IconName; name: string; note: string; places: Route[]; beside?: boolean; tab?: Tab; stages?: Stage[] };

  const kinds = [Kind.StateMachine, Kind.Cluster, Kind.ECSService, Kind.TaskDefinition, Kind.Function, Kind.Repository, Kind.Instance, Kind.Queue, Kind.Parameter, Kind.Secret, Kind.Topic, Kind.API, Kind.Table, Kind.Database, Kind.Cache, Kind.Dashboard, Kind.LogGroup];
  const serviceNames = { stepfunctions: "Step Functions", ecs: "ECS", lambda: "Lambda", ecr: "ECR", ec2: "EC2", dynamodb: "DynamoDB", rds: "RDS", elasticache: "ElastiCache", apigateway: "API Gateway", sns: "SNS", sqs: "SQS", parameters: "Parameter Store", secrets: "Secrets Manager", dashboards: "Dashboards", logs: "CloudWatch Logs" };
  const command = System.IsMac() ? "⌘" : t("key.ctrl");
  const signedIn = stages.views.filter((v) => v.status.state === State.StateSignedIn).map((v) => v.stage);
  const stageOf = (id: string) => signedIn.find((s) => s.id === id);

  let dialog: HTMLDialogElement;
  let list = $state<HTMLElement>();
  let query = $state("");
  let onlyStage = $state("");
  /** The key of the row the user has chosen. Rows move while results arrive. */
  let selected = $state("");
  let found = $state.raw<Found[]>([]);
  let failures = $state.raw<{ stage: string; kind: Kind; error: string }[]>([]);
  let loading = $state(0);
  /** Requests that the user no longer waits for once the dialog is closed. */
  const calls = new Set<CancellablePromise<unknown>>();

  onMount(() => {
    dialog.showModal();
    for (const stage of signedIn) for (const kind of kinds) load(stage.id, stage.name, kind);
  });
  onDestroy(() => calls.forEach((call) => call.cancel()));

  async function load(stageId: string, stage: string, kind: Kind) {
    const call = Catalog.Resources(stageId, kind);
    calls.add(call);
    loading++;
    try {
      const resources = (await call) ?? [];
      found = [...found, ...resources.map((resource) => ({ stageId, resource }))];
    } catch (e) {
      failures = [...failures, { stage, kind, error: errorText(e) }];
    }
    calls.delete(call);
    loading--;
  }

  const inStage = (stageId: string) => !onlyStage || stageId === onlyStage;
  const order = new Map(signedIn.map((s, i) => [s.id, i]));
  const groups = $derived(
    findResources(
      found.filter((f) => inStage(f.stageId)).sort((a, b) => order.get(a.stageId)! - order.get(b.stageId)!),
      query,
    ),
  );
  const more = $derived(groups.reduce((n, g) => n + g.more, 0));

  /** An execution whose ID the user has pasted. */
  const id = $derived(readExecutionId(query));
  /** Whether the query may just as well be a part of another name. */
  const guess = $derived(!!id && "guess" in id);
  const idKey = $derived(JSON.stringify(id));
  let execution = $state.raw<{ searching?: boolean; routes: Route[]; error?: string }>();
  const foundExecutions = $derived((execution?.routes ?? []).filter((r) => inStage(r.stageId)));
  const count = $derived(groups.reduce((n, g) => n + g.hits.length + g.more, foundExecutions.length));
  $effect(() => {
    void idKey;
    return untrack(findExecution);
  });

  /** Looks for the execution and returns what stops the search. */
  function findExecution(): (() => void) | undefined {
    execution = undefined;
    if (!id) return undefined;
    if ("arn" in id) {
      const owner = signedIn.find((s) => s.accountId === id.account && s.region === id.region);
      execution = { routes: owner ? [{ stageId: owner.id, view: "execution", execution: id.arn }] : [] };
      return undefined;
    }
    const { name } = id;
    execution = { searching: true, routes: [] };
    if (!guess) return findByName(name);
    // Every search asks AWS for all state machines, so wait until the user has typed all of it.
    let stop = () => {};
    const timer = setTimeout(() => (stop = findByName(name)), typingPause);
    return () => {
      clearTimeout(timer);
      stop();
    };
  }

  function findByName(name: string): () => void {
    const searches = signedIn.map((stage) => ({ stage, call: StepFunctions.FindExecution(stage.id, name) }));
    let current = true;
    Promise.allSettled(searches.map((s) => s.call)).then((results) => {
      if (!current) return;
      const routes = results.flatMap((r, i): Route[] =>
        r.status === "fulfilled" && r.value ? [{ stageId: searches[i].stage.id, view: "execution", execution: r.value }] : [],
      );
      const failed = results.find((r) => r.status === "rejected");
      execution = { routes, error: failed && errorText(failed.reason) };
    });
    return () => {
      current = false;
      searches.forEach((s) => s.call.cancel());
    };
  }

  function toRow({ key, name, places }: Hit, heading?: string): Row {
    const routes = places.map(({ stageId, resource }) => routeTo(stageId, resource));
    return { key, heading, icon: iconOf(routes[0]), name, note: kindOfResource(places[0].resource), places: routes };
  }

  /** More of them would push the resources out of sight. The overview of the tabs has all. */
  const mostTabs = 5;
  /** The tabs that match, so that the user finds what is open already. */
  const openTabs = $derived(
    bestTabs(workspace.tabs.map(entryOf), query, workspace.tab)
      .filter((entry) => !onlyStage || entry.stages.some((s) => s.id === onlyStage))
      .slice(0, mostTabs)
      .map(({ tab, title, icon, note, stages }, i): Row => ({ key: `tab|${tab.id}`, heading: i ? undefined : t("tabs.opened"), icon, name: title, note, places: [], tab, stages })),
  );

  const rows = $derived.by((): Row[] => {
    if (!query.trim()) {
      const known = favourites.all.filter((f) => stageOf(f.stageId));
      return known.map(({ stageId, resource }, i) =>
        toRow({ key: `${stageId}|${resource.kind}|${resource.id}`, name: resource.name, places: [{ stageId, resource }] }, i ? undefined : t("shell.favourites")),
      );
    }
    const executions = foundExecutions.map((route, i): Row => ({
      key: `execution|${route.stageId}`,
      heading: i ? undefined : "Step Functions",
      icon: "flow",
      name: route.view === "execution" ? executionName(route.execution) : "",
      note: t("kind.execution"),
      places: [route],
    }));
    const resources = groups.flatMap((g) => g.hits.map((hit, i) => toRow(hit, i ? undefined : serviceNames[g.service])));
    // Only the best match, or the actions would hide the rest.
    const both = resources.find((r) => r.places.length > 1);
    if (!both) return [...openTabs, ...executions, ...resources];
    const places = both.places.slice(0, 2);
    const names = places.map((p) => stageOf(p.stageId)!.name).join(t("compare.and"));
    const action: Row = { key: "compare", heading: t("search.actions"), icon: "split", name: t("compare.both", { stages: names }), note: both.name, places, beside: true };
    return [...openTabs, ...executions, ...resources, action];
  });
  /** Until the user chooses a row, Enter leads somewhere else than to the tab they are in. */
  const chosen = $derived(rows.some((r) => r.key === selected) ? selected : rows.find((r) => r.tab !== workspace.tab)?.key);
  const index = $derived(Math.max(0, rows.findIndex((r) => r.key === chosen)));

  /** Where Enter leads: the stage the user is in, if the resource is there. */
  function preferred(row: Row): Route {
    const here = workspace.tab.pane.navigation.current?.stageId;
    return row.places.find((p) => p.stageId === here) ?? row.places[0];
  }

  function open(row: Row, route = preferred(row), inWindow = false) {
    if (row.tab) {
      dialog.close();
      if (inWindow) workspace.detach(row.tab);
      else workspace.select(row.tab);
      return;
    }
    const routes = row.beside ? row.places : [route];
    dialog.close();
    if (inWindow) openWindow(routes);
    else if (row.beside) workspace.open(routes);
    else workspace.tab.pane.navigation.go(route);
  }

  function press(e: KeyboardEvent) {
    const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (by && rows.length) {
      e.preventDefault(); // or the caret moves as well
      selected = rows[(index + by + rows.length) % rows.length].key;
    } else if (e.key === "Enter" && !e.isComposing && rows[index]) {
      e.preventDefault();
      open(rows[index], undefined, System.IsMac() ? e.metaKey : e.ctrlKey);
    }
  }

  $effect(() => {
    list?.children[index]?.scrollIntoView({ block: "nearest" });
  });

  function choose(stageId: string) {
    onlyStage = stageId;
    selected = "";
  }
</script>

<!-- Escape closes a modal dialog by itself. A click beside it hits the dialog, but none of its parts. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dialog} {onclose} aria-label={t("search.title")} onclick={(e) => e.target === dialog && dialog.close()}>
  <div class="content">
    <label>
      <Icon name="search" size={18} />
      <!-- svelte-ignore a11y_autofocus -->
      <input
        type="text"
        role="combobox"
        aria-expanded="true"
        aria-controls="search-results"
        aria-activedescendant={rows.length ? `search-${index}` : undefined}
        aria-label={t("search.title")}
        placeholder={t("search.hint")}
        autocomplete="off"
        spellcheck="false"
        autofocus
        value={query}
        oninput={(e) => ((query = e.currentTarget.value), (selected = ""))}
        onkeydown={press}
      />
      <kbd>Esc</kbd>
    </label>
    <div class="scopes">
      <Pill pressed={!onlyStage} onclick={() => choose("")}>{t("search.allStages")}</Pill>
      {#each signedIn as stage (stage.id)}
        <Pill pressed={onlyStage === stage.id} onclick={() => choose(stage.id)}>{stage.name}</Pill>
      {/each}
      <span class="muted" role="status">
        {#if loading}
          {t("search.loading")}
        {:else if query.trim() && (!id || guess)}
          {count === 1 ? t("search.hit") : t("search.hits", { count: number(count) })}
        {/if}
      </span>
    </div>
    <div class="results">
      <ul bind:this={list} id="search-results" role="listbox" aria-label={t("search.title")}>
        {#each rows as row, i (row.key)}
          <!-- The input handles the keys. -->
          <li id="search-{i}" role="option" aria-selected={i === index} onclick={() => open(row)} oncontextmenu={(e) => row.beside || row.tab || offerPlaces(e, preferred(row))} onpointermove={(e) => (e.movementX || e.movementY) && (selected = row.key)}>
            {#if row.heading}<h2>{row.heading}</h2>{/if}
            <div class={["row", { selected: i === index }]}>
              <Icon name={row.icon} />
              <strong>{#each highlight(row.name, row.beside ? "" : query) as part, n (n)}{#if n % 2}<mark>{part}</mark>{:else}{part}{/if}{/each}</strong>
              <span class="muted">{row.note}</span>
              <span class="places">
                {#each row.stages ?? [] as stage (stage.id)}<StageTag {stage} brief />{/each}
                {#each row.places as route (route.stageId)}
                  {const stage = $derived(stageOf(route.stageId)!)}
                  {#if row.beside}
                    <StageTag {stage} brief />
                  {:else}
                    <button
                      type="button"
                      tabindex="-1"
                      class={{ target: i === index && row.places.length > 1 && route === preferred(row) }}
                      onclick={(e) => (e.stopPropagation(), open(row, route))}
                    >
                      <StageTag {stage} brief />
                    </button>
                  {/if}
                {/each}
              </span>
              {#if i === index}<kbd>{row.tab ? t(row.tab === workspace.tab ? "tabs.shown" : "tabs.go") : "Enter"}</kbd>{/if}
            </div>
          </li>
        {/each}
      </ul>
      {#if more}<p>{t("search.more", { count: number(more) })}</p>{/if}
      {#if execution?.searching}
        <p role="status">{t("search.executions")}</p>
      {:else if execution?.error && !(guess && rows.length)}
        <p class="bad" role="alert">{execution.error}</p>
      {:else if execution && !execution.routes.length && !guess}
        <p role="status">{t("search.noExecution")}</p>
      {:else if !signedIn.length}
        <p>{t("search.noStage")}</p>
      {:else if query.trim() && !loading && !rows.length}
        <p>{t("search.none")}</p>
      {/if}
      {#each failures as { stage, kind, error } (stage + kind)}
        <p class="bad" title={error}>
          {t("search.failed", { stage, what: kind === Kind.ECSService ? "Services" : t(`kind.${kind}` as "kind.cluster") })}
        </p>
      {/each}
    </div>
    <footer>
      <span><kbd>↑</kbd> <kbd>↓</kbd> {t("search.choose")}</span>
      <span><kbd>{command} Enter</kbd> {t("search.window")}</span>
      <span class="end">{t("search.paste")}</span>
    </footer>
  </div>
</dialog>

<style>
  dialog {
    width: min(720px, 88vw);
    max-height: 72vh;
    margin-top: 11vh;
    padding: 0;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
    color: var(--text);
    box-shadow: 0 16px 48px rgb(0 0 0 / 0.3);
  }
  dialog[open] {
    display: flex;
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 0.28);
  }
  .content {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  label {
    flex: none;
    padding: 12px 16px;
    display: flex;
    align-items: center;
    gap: 11px;
    border-bottom: 1px solid var(--line);
  }
  input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: transparent;
    font-size: 16px;
  }
  input::placeholder {
    color: var(--hint);
  }
  kbd {
    padding: 1px 6px;
    border: 1px solid var(--line);
    border-radius: min(var(--radius), 5px);
    background: var(--panel);
    font: inherit;
    font-size: 11px;
    white-space: nowrap;
  }
  .scopes {
    flex: none;
    padding: 9px 12px;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    border-bottom: 1px solid var(--line);
  }
  .scopes > span {
    margin-left: auto;
  }
  .results {
    flex: 1;
    min-height: 80px;
    padding: 0 6px 6px;
    overflow: auto;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  h2 {
    padding: 10px 9px 4px;
    color: var(--muted);
    font-size: 11px;
    font-weight: 600;
  }
  .row {
    min-height: 36px;
    padding: 0 9px;
    display: flex;
    align-items: center;
    gap: 9px;
    border-radius: var(--radius);
  }
  .row > :global(svg) {
    color: var(--accent);
  }
  .selected {
    background: var(--selected);
  }
  .row strong {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .row > .muted {
    flex: none;
  }
  mark {
    background: transparent;
    color: inherit;
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .places {
    margin-left: auto;
    flex: none;
    display: flex;
    gap: 4px;
  }
  .places button {
    padding: 2px;
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
  }
  .places button:hover,
  .places .target {
    box-shadow: 0 0 0 1.5px var(--accent);
  }
  .results > p {
    padding: 8px 9px;
    color: var(--muted);
  }
  .results > .bad {
    color: var(--bad);
  }
  footer {
    flex: none;
    padding: 8px 14px;
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    border-top: 1px solid var(--line);
    background: var(--panel);
    color: var(--muted);
  }
  .end {
    margin-left: auto;
  }
</style>
