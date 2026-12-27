<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, TaskState, type Filter, type ServiceInfo } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { errorText, nameOf } from "../lib/format";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import Pill from "../lib/Pill.svelte";
  import { Polled } from "../lib/polled.svelte";
  import type { Route } from "../lib/navigation.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { resourceOf } from "../lib/routes";
  import { usePane } from "../lib/workspace.svelte";
  import { Origins } from "./origins.svelte";
  import { ChosenTask } from "./chosenTask.svelte";
  import TaskPanel from "./TaskPanel.svelte";
  import { changing, matches, serviceState } from "./tasks";
  import TaskTable from "./TaskTable.svelte";

  const pane = usePane();
  let { stage, cluster: arn }: { stage: Stage; cluster: string } = $props();
  const routeOf = (s: ServiceInfo): Route => ({ stageId: stage.id, view: "service", cluster: arn, service: s.arn });

  // The parent creates a new view for every cluster.
  // svelte-ignore state_referenced_locally
  const origins = new Origins(stage.id);
  const cluster = new Polled(
    () => Service.Cluster(stage.id, arn),
    (c) => (c && (changing(c.tasks.tasks ?? []) || c.services?.some((s) => serviceState(s) === "deploying")) ? 10_000 : 60_000),
  );
  untrack(() => cluster.refresh());
  let saving = 0;
  onDestroy(() => {
    cluster.stop();
    origins.stop();
    beside.stop();
  });

  let filter = $state.raw<Filter>();
  let filterError = $state("");
  untrack(async () => (filter = await Service.Filter(stage.id, arn)));
  const selection = new ChosenTask();

  const language = $derived(preferences.view.activeLanguage);
  const services = $derived(cluster.value?.services ?? []);
  const tasks = $derived(cluster.value?.tasks.tasks ?? []);
  const visible = $derived(filter ? tasks.filter((task) => matches(task, filter!, origins.of(task))) : []);
  const states = $derived(
    Object.values(TaskState)
      .map((state) => ({ state, count: tasks.filter((task) => task.state === state).length }))
      .filter(({ state, count }) => count || filter?.states?.includes(state)),
  );
  const chosen = $derived(selection.in(tasks));
  /** The ARN of the service that is shown next to the list. */
  const shownService = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route && "service" in route ? route.service : "";
  });
  const beside = new BesideList(pane, () => shownService, () => services, (s) => s.arn, routeOf);

  $effect(() => {
    const current = tasks;
    untrack(() => origins.update(current));
  });

  function change(next: Partial<Filter>) {
    filter = { ...filter!, ...next };
    clearTimeout(saving);
    // The user may still be typing.
    saving = window.setTimeout(() => {
      Service.SaveFilter(stage.id, arn, filter!).catch((e) => (filterError = errorText(e)));
    }, 300);
  }

  function toggle(state: TaskState) {
    const old = filter!.states ?? [];
    change({ states: old.includes(state) ? old.filter((s) => s !== state) : [...old, state] });
  }
</script>

<div class="view">
  <ViewHeader {stage} title={nameOf(arn)} resource={resourceOf({ stageId: stage.id, view: "cluster", cluster: arn })}>
    <span class="muted">ECS-Cluster</span>
    {#snippet actions()}
      {#if cluster.updated}<span class="muted">{t("list.updated", { time: cluster.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={cluster.loading} onclick={() => cluster.refresh()} aria-label={t("list.refresh")} title={t("list.refresh")}>
        <Icon name="refresh" />
      </Button>
    {/snippet}
  </ViewHeader>
  {#if cluster.error}<Problem error={cluster.error} retry={() => cluster.refresh()} />{/if}
  {#if filterError}<Problem error={filterError} retry={() => ((filterError = ""), change({}))} />{/if}
  {#if cluster.value}
    {#if services.length}
      <div class={["panel services", { small: chosen }]}>
        <div class="bar"><strong>Services</strong><span class="muted">{number(services.length)}</span></div>
        <div class="scroll" {@attach rowKeys(`services|${stage.id}|${arn}`, beside.step)}>
          <table>
            <thead>
              <tr>
                <th>{t("clusters.name")}</th>
                <th class="state">{t("executions.status")}</th>
                <th class="count" title={t("services.tasks.note")}>Tasks</th>
                <th>{t("tasks.definition")}</th>
              </tr>
            </thead>
            <tbody>
              {#each services as s (s.arn)}
                <tr
                  class={{ selected: s.arn === beside.marked }}
                  onclick={() => beside.choose(s)}
                  oncontextmenu={(e) => offerPlaces(e, routeOf(s))}
                  {@attach s.arn === beside.marked && follow}
                >
                  <td><button type="button" aria-pressed={s.arn === beside.marked}><Icon name="box" size={13} />{s.name}</button></td>
                  <td><StatusLabel status={serviceState(s)} /></td>
                  <td>{number(s.running)} / {number(s.desired)}</td>
                  <td>{s.definition}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}
    <div class="panel tasks">
      <div class="bar">
        <strong>Tasks</strong>
        {#if filter}
          <Pill pressed={!filter.states?.length} onclick={() => change({ states: [] })}>
            {t("flow.filter.all")}
            {number(tasks.length)}{cluster.value.tasks.limited ? "+" : ""}
          </Pill>
          {#each states as { state, count } (state)}
            <Pill pressed={!!filter.states?.includes(state)} onclick={() => toggle(state)}>
              {t(`status.${state}` as Key)}
              {number(count)}
            </Pill>
          {/each}
          <input
            class="control search"
            type="search"
            placeholder={t("tasks.search")}
            aria-label={t("tasks.search")}
            value={filter.search}
            oninput={(e) => change({ search: e.currentTarget.value })}
          />
        {/if}
      </div>
      <div class="scroll">
        <TaskTable name={arn} {stage} tasks={visible} bind:selected={selection.arn} {origins} />
        {#if filter && !visible.length}<p>{t(tasks.length ? "list.noMatch" : "tasks.noneInCluster")}</p>{/if}
        <p class="note">{t(cluster.value.tasks.limited ? "tasks.limited" : "tasks.retention")}</p>
      </div>
    </div>
    {#if chosen}
      {#key chosen.arn}
        <div class="logs"><TaskPanel {stage} cluster={arn} task={chosen} {origins} onstop={() => cluster.refresh()} onclose={() => (selection.arn = "")} /></div>
      {/key}
    {/if}
  {:else if !cluster.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .services {
    flex: 0 1 auto;
    max-height: 30%;
    min-height: 96px;
  }
  /* The logs need the room. */
  .services.small {
    max-height: 20%;
  }
  /* Half a window is too narrow for all columns. */
  .services table {
    min-width: 640px;
  }
  tr.selected {
    background: var(--selected);
  }
  .state {
    width: 220px;
  }
  .count {
    width: 90px;
  }
  .tasks {
    flex: 1 1 35%;
    min-height: 140px;
  }
  .logs {
    flex: 1 1 35%;
    min-height: 180px;
    display: flex;
    flex-direction: column;
  }
  .note {
    font-size: 11px;
  }
</style>
