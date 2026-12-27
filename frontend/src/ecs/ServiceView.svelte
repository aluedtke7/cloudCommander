<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type ServiceHealth, type Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, nameOf } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { lasted } from "../lib/localized";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { resourceOf } from "../lib/routes";
  import { useNavigation } from "../lib/workspace.svelte";
  import RedeployDialog from "./RedeployDialog.svelte";
  import ScaleDialog from "./ScaleDialog.svelte";
  import ServiceTiles from "./ServiceTiles.svelte";
  import { ChosenTask } from "./chosenTask.svelte";
  import TaskPanel from "./TaskPanel.svelte";
  import { changing, deployedRevisions, serviceState, size } from "./tasks";
  import TaskTable from "./TaskTable.svelte";

  const navigation = useNavigation();
  let { stage, cluster, service: arn }: { stage: Stage; cluster: string; service: string } = $props();

  const service = new Polled(
    () => Service.Details(stage.id, cluster, arn),
    (s) => (s && (changing(s.tasks.tasks ?? []) || serviceState(s.info) !== "steady") ? 10_000 : 60_000),
  );
  const health = new Loader<ServiceHealth>();
  untrack(() => service.refresh());
  onDestroy(() => {
    service.stop();
    health.cancel();
  });

  let search = $state("");
  /** Whether the user is asked about a new deployment. */
  let deploying = $state(false);
  /** Whether the user is asked for another number of tasks. */
  let scaling = $state(false);
  const selection = new ChosenTask();

  const language = $derived(preferences.view.activeLanguage);
  const detail = $derived(service.value);
  const tasks = $derived(detail?.tasks.tasks ?? []);
  const chosen = $derived(selection.in(tasks));
  const events = $derived((detail?.events ?? []).filter((e) => e.message.toLowerCase().includes(search.trim().toLowerCase())));
  const deployment = $derived.by(() => {
    const { minimumPercent, maximumPercent } = detail?.config ?? {};
    return minimumPercent == null || maximumPercent == null ? "" : t("service.rolling", { minimum: String(minimumPercent), maximum: String(maximumPercent) });
  });

  $effect(() => {
    if (!detail) return;
    const request = Service.Health(stage.id, cluster, detail.info.name, detail.config.targetGroups);
    untrack(() => health.load(request, true));
  });

  function showRevisions() {
    navigation.go({ stageId: stage.id, view: "revisions", cluster, service: arn, deployed: deployedRevisions(detail!) });
  }

  function openLogs(running: Task[]) {
    const refs = running.map(({ arn, definition }) => ({ arn, definition }));
    navigation.go({ stageId: stage.id, view: "logs", target: { path: [nameOf(cluster), nameOf(arn)], tasks: refs } });
  }
</script>

<div class="view">
  <ViewHeader {stage} title={nameOf(arn)} resource={resourceOf({ stageId: stage.id, view: "service", cluster, service: arn })}>
    {#if detail}<StatusLabel status={serviceState(detail.info)} />{/if}
    {#snippet actions()}
      {const running = $derived(tasks.filter((task) => task.state === "running"))}
      <Button onclick={() => navigation.go({ stageId: stage.id, view: "cluster", cluster })}>{nameOf(cluster)}</Button>
      <Button primary disabled={!running.length} onclick={() => openLogs(running)}>{t("service.logs")}</Button>
      <Button disabled={service.loading} onclick={() => service.refresh()} aria-label={t("list.refresh")} title={t("list.refresh")}>
        <Icon name="refresh" />
      </Button>
    {/snippet}
  </ViewHeader>
  {#if service.error}<Problem error={service.error} retry={() => service.refresh()} />{/if}
  {#if detail}
    <ServiceTiles info={detail.info} health={health.value} balanced={!!detail.config.targetGroups?.length} />
    <div class="pair">
      <div class="panel deployments">
        <div class="bar">
          <strong>Deployments</strong>
          <span class="end"></span>
          {#if stage.protection !== Protection.ProtectionReadOnly}
            <Button onclick={() => (scaling = true)}>{t("scale.action")}</Button>
            <Button onclick={() => (deploying = true)}>{t("redeploy.action")}</Button>
          {/if}
        </div>
        <div class="scroll">
          <table>
            <thead>
              <tr>
                <th>{t("executions.status")}</th>
                <th>Revision</th>
                <th class="time">{t("executions.started")}</th>
                <th class="lasted">{t("executions.duration")}</th>
              </tr>
            </thead>
            <tbody>
              {#each detail.deployments ?? [] as d (d.id)}
                <tr title={d.reason}>
                  <td><StatusLabel status={d.current ? "current" : d.status} /></td>
                  <td>{d.definition}</td>
                  <td>{dateTime(new Date(d.started), language)}</td>
                  <td>{lasted({ started: d.started, stopped: d.finished })}</td>
                </tr>
              {/each}
            </tbody>
          </table>
          {#if detail.historyError}
            <p>{t("service.noHistory", { error: detail.historyError })}</p>
          {:else if !detail.deployments?.length}
            <p>{t("service.noDeployments")}</p>
          {/if}
        </div>
      </div>
      <div class="panel">
        <div class="bar">
          <strong>{t("service.config")}</strong>
          <span class="end"></span>
          <Button onclick={showRevisions}>{t("revision.show")}</Button>
        </div>
        <dl class="scroll">
          <dt>{t("tasks.definition")}</dt>
          <dd>{detail.info.definition}</dd>
          <dt>{t("tasks.size")}</dt>
          <dd>{size(detail.config.cpu, detail.config.memory, language) || "–"}</dd>
          <dt>{t("service.launchType")}</dt>
          <dd>{detail.info.launchType || "–"}</dd>
          {#if deployment}
            <dt>Deployment</dt>
            <dd>{deployment}</dd>
          {/if}
          <dt>Circuit Breaker</dt>
          <dd>{t(detail.config.circuitBreaker ? (detail.config.rollback ? "service.breaker.rollback" : "service.breaker.on") : "service.breaker.off")}</dd>
          {#each detail.config.logGroups ?? [] as group (group)}
            <dt>{t("service.logGroup")}</dt>
            <dd>{group}</dd>
          {/each}
        </dl>
      </div>
    </div>
    <div class="pair">
      <div class="panel">
        <div class="bar">
          <strong>{t("view.events")}</strong>
          <input class="control search" type="search" placeholder={t("service.searchEvents")} aria-label={t("service.searchEvents")} bind:value={search} />
        </div>
        <ul class="scroll">
          {#each events as e (e.id)}
            <li><time>{dateTime(new Date(e.time), language)}</time><span>{e.message}</span></li>
          {:else}
            <li>{t(detail.events?.length ? "list.noMatch" : "service.noEvents")}</li>
          {/each}
        </ul>
      </div>
      <div class="panel wide">
        <div class="bar"><strong>Tasks</strong></div>
        <div class="scroll">
          <TaskTable name={arn} {stage} {tasks} bind:selected={selection.arn} />
          {#if !tasks.length}<p>{t("tasks.noneInCluster")}</p>{/if}
        </div>
      </div>
    </div>
    {#if chosen}
      {#key chosen.arn}
        <div class="logs"><TaskPanel {stage} {cluster} task={chosen} onstop={() => service.refresh()} onclose={() => (selection.arn = "")} /></div>
      {/key}
    {/if}
  {:else if !service.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

{#if deploying && detail}
  <RedeployDialog {stage} {cluster} {detail} ondeploy={() => service.refresh()} onclose={() => (deploying = false)} />
{/if}

{#if scaling && detail}
  <ScaleDialog
    {stage}
    {cluster}
    info={detail.info}
    health={health.value}
    onscale={() => service.refresh()}
    onclose={() => (scaling = false)}
  />
{/if}

<style>
  .pair {
    flex: 1 1 0;
    min-height: 130px;
    display: flex;
    gap: 10px;
  }
  .pair > .panel {
    min-width: 0;
  }
  .deployments,
  .wide {
    flex: 1.7;
  }
  .end {
    flex: 1;
  }
  .time {
    width: 112px;
  }
  .lasted {
    width: 100px;
  }
  dl {
    margin: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: auto 1fr;
    align-content: start;
    gap: 5px 14px;
    user-select: text;
    -webkit-user-select: text;
  }
  dt {
    color: var(--muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
    user-select: text;
    -webkit-user-select: text;
  }
  li {
    padding: 6px 12px;
    display: flex;
    gap: 10px;
    border-bottom: 1px solid var(--line);
    overflow-wrap: anywhere;
  }
  time {
    flex: none;
    color: var(--muted);
  }
  .logs {
    flex: 1.4 1 0;
    min-height: 180px;
    display: flex;
    flex-direction: column;
  }
  .view {
    container-type: inline-size;
  }
  /* Next to the list there is no room for pairs. The tasks and their logs come first. */
  @container (width < 640px) {
    .pair {
      display: contents;
    }
    .pair > .panel {
      flex: none;
      height: 210px;
      order: 2;
    }
    .pair > .wide {
      order: 1;
    }
    .logs {
      flex: none;
      height: 340px;
      order: 1;
    }
  }
</style>
