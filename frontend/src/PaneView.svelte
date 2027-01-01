<script lang="ts">
  import Chooser from "./Chooser.svelte";
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import Cluster from "./ecs/Cluster.svelte";
  import Clusters from "./ecs/Clusters.svelte";
  import RevisionView from "./ecs/RevisionView.svelte";
  import ServiceView from "./ecs/ServiceView.svelte";
  import TaskDefinitions from "./ecs/TaskDefinitions.svelte";
  import TaskDefinitionView from "./ecs/TaskDefinitionView.svelte";
  import { drag } from "./lib/drag.svelte";
  import { accountId } from "./lib/format";
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";
  import { titleOf } from "./lib/routes";
  import { withKeys } from "./lib/shortcuts";
  import { shownRoute, stages } from "./lib/stages.svelte";
  import { describePane } from "./lib/tabs";
  import { providePane, type Pane } from "./lib/workspace.svelte";
  import Instances from "./ec2/Instances.svelte";
  import InstanceView from "./ec2/InstanceView.svelte";
  import DashboardView from "./dashboards/DashboardView.svelte";
  import Dashboards from "./dashboards/Dashboards.svelte";
  import OwnDashboard from "./dashboards/OwnDashboard.svelte";
  import { stagesWithDashboard } from "./dashboards/ranges.svelte";
  import Apis from "./apigateway/Apis.svelte";
  import Requests from "./apigateway/Requests.svelte";
  import ApiView from "./apigateway/ApiView.svelte";
  import Tables from "./dynamodb/Tables.svelte";
  import Items from "./dynamodb/Items.svelte";
  import TableView from "./dynamodb/TableView.svelte";
  import Caches from "./elasticache/Caches.svelte";
  import CacheView from "./elasticache/CacheView.svelte";
  import Databases from "./rds/Databases.svelte";
  import DatabaseView from "./rds/DatabaseView.svelte";
  import Topics from "./sns/Topics.svelte";
  import TopicView from "./sns/TopicView.svelte";
  import Queues from "./sqs/Queues.svelte";
  import QueueView from "./sqs/QueueView.svelte";
  import ParameterComparison from "./parameters/ParameterComparison.svelte";
  import Parameters from "./parameters/Parameters.svelte";
  import ParameterView from "./parameters/ParameterView.svelte";
  import Secrets from "./secrets/Secrets.svelte";
  import SecretView from "./secrets/SecretView.svelte";
  import Repositories from "./ecr/Repositories.svelte";
  import RepositoryView from "./ecr/RepositoryView.svelte";
  import Functions from "./lambda/Functions.svelte";
  import FunctionView from "./lambda/FunctionView.svelte";
  import LogGroup from "./logs/LogGroup.svelte";
  import LogGroups from "./logs/LogGroups.svelte";
  import LogPage from "./logs/LogPage.svelte";
  import StagePane from "./StagePane.svelte";
  import Execution from "./stepfunctions/Execution.svelte";
  import Executions from "./stepfunctions/Executions.svelte";
  import StateMachines from "./stepfunctions/StateMachines.svelte";
  import Welcome from "./Welcome.svelte";

  /** Shows a view of a tab. */
  let { pane }: { pane: Pane } = $props();

  // The parent creates a new view for every pane.
  // svelte-ignore state_referenced_locally
  providePane(pane);

  const route = $derived(shownRoute(pane.navigation.current));
  const { tab } = $derived(pane);

  const follows = $derived(tab.panes.some((p) => p.follower === pane));

  /** Dashboards next to each other always show the same time. */
  const coupled = $derived(route?.view === "dashboard" && stagesWithDashboard(tab).length > 1);

  const movable = $derived(tab.split && !tab.frozen);

  /** The header is the handle to move the view. */
  function grab(e: PointerEvent) {
    if (movable && !(e.target as Element).closest("button")) drag.press(() => ({ pane, description: describePane(pane) }), e);
  }
  const view = $derived(stages.views.find((v) => v.stage.id === route?.stageId));
  // Looking at the data of a step does not leave the execution, nor does another stream leave the log group, nor JSON the task definition.
  const place = $derived(JSON.stringify({ ...route, data: undefined, step: undefined, invocation: undefined, stream: undefined, json: undefined }));
</script>

{#snippet tools()}
  {#if !tab.full}
    <button type="button" aria-label={t("menu.splitRight")} title={tab.pane === pane ? withKeys(t("menu.splitRight"), "splitRight") : t("menu.splitRight")} onclick={() => tab.owner.split("right", pane)}>
      <Icon name="split" size={13} />
    </button>
    <button type="button" aria-label={t("menu.splitDown")} title={tab.pane === pane ? withKeys(t("menu.splitDown"), "splitDown") : t("menu.splitDown")} onclick={() => tab.owner.split("bottom", pane)}>
      <Icon name="splitDown" size={13} />
    </button>
  {/if}
  {#if movable}
    <button type="button" aria-label={t("menu.closeView")} title={t("menu.closeView")} onclick={() => tab.owner.closePane(pane)}>
      <Icon name="cross" size={12} />
    </button>
  {/if}
{/snippet}

<!-- Menus and the sidebar apply to the view the user has turned to. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="pane" onpointerdowncapture={() => tab.activate(pane)} onfocusincapture={() => tab.activate(pane)}>
  {#if pane.asking}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <header class={{ active: tab.pane === pane, handle: movable }} title={movable ? t("move.hint") : undefined} onpointerdown={grab}>
      <strong>{t("chooser.view")}</strong><span></span>{@render tools()}
    </header>
  {:else if tab.split && route?.view === "ownDashboard"}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <header class={{ active: tab.pane === pane, handle: movable }} title={movable ? t("move.hint") : undefined} onpointerdown={grab}>
      <strong>{t("own.title")}</strong><span></span>{@render tools()}
    </header>
  {:else if tab.split && view}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <header class={["stage-" + view.stage.color, { active: tab.pane === pane, handle: movable }]} title={movable ? t("move.hint") : undefined} onpointerdown={grab}>
      <strong>{view.stage.name}</strong>
      <span>{accountId(view.stage.accountId)} · {view.stage.region}</span>
      {#if follows}<small title={t("shell.follows.note")}><Icon name="swap" size={12} />{t("shell.follows")}</small>{:else if coupled}<small title={t("dashboard.coupled.note")}><Icon name="swap" size={12} />{t("dashboard.coupled")}</small>{/if}
      {@render tools()}
    </header>
  {/if}
  {#if pane.asking}
    <Chooser {pane} />
  {:else if route?.view === "ownDashboard"}
    {#key place}<OwnDashboard id={route.dashboard} />{/key}
  {:else if !view || !route}
    <Welcome />
  {:else}
    {#key place}
      {#if route.view === "stage" || view.status.state !== State.StateSignedIn}
        <StagePane {view} />
      {:else if route.view === "stateMachines"}
        <StateMachines stage={view.stage} />
      {:else if route.view === "executions"}
        <Executions stage={view.stage} stateMachine={route.stateMachine} />
      {:else if route.view === "execution"}
        <Execution stage={view.stage} execution={route.execution} data={route.data} step={route.step} invocation={route.invocation} />
      {:else if route.view === "clusters"}
        <Clusters stage={view.stage} />
      {:else if route.view === "cluster"}
        <Cluster stage={view.stage} cluster={route.cluster} />
      {:else if route.view === "service"}
        <ServiceView stage={view.stage} cluster={route.cluster} service={route.service} />
      {:else if route.view === "revisions"}
        <RevisionView
          stage={view.stage}
          title={titleOf(route)}
          deployed={route.deployed}
          current={route.deployed[0]}
          back={{ label: t("revision.back"), route: { stageId: route.stageId, view: "service", cluster: route.cluster, service: route.service } }}
        />
      {:else if route.view === "taskDefinitions"}
        <TaskDefinitions stage={view.stage} />
      {:else if route.view === "taskDefinition"}
        <TaskDefinitionView stage={view.stage} family={route.family} json={route.json} />
      {:else if route.view === "definitionRevisions"}
        <RevisionView
          stage={view.stage}
          title={route.family}
          deployed={[route.revision]}
          back={{ label: t("definitions.back"), route: { stageId: route.stageId, view: "taskDefinition", family: route.family } }}
        />
      {:else if route.view === "functions"}
        <Functions stage={view.stage} />
      {:else if route.view === "function"}
        <FunctionView stage={view.stage} function={route.function} />
      {:else if route.view === "repositories"}
        <Repositories stage={view.stage} />
      {:else if route.view === "repository"}
        <RepositoryView stage={view.stage} repository={route.repository} />
      {:else if route.view === "instances"}
        <Instances stage={view.stage} />
      {:else if route.view === "instance"}
        <InstanceView stage={view.stage} instance={route.instance} name={route.name} />
      {:else if route.view === "queues"}
        <Queues stage={view.stage} />
      {:else if route.view === "queue"}
        <QueueView stage={view.stage} url={route.queue} />
      {:else if route.view === "parameters"}
        <Parameters stage={view.stage} />
      {:else if route.view === "parameter"}
        <ParameterView stage={view.stage} name={route.parameter} />
      {:else if route.view === "parameterComparison"}
        <ParameterComparison stage={view.stage} folder={route.folder} other={route.other} />
      {:else if route.view === "topics"}
        <Topics stage={view.stage} />
      {:else if route.view === "topic"}
        <TopicView stage={view.stage} arn={route.topic} />
      {:else if route.view === "apis"}
        <Apis stage={view.stage} />
      {:else if route.view === "api"}
        <ApiView stage={view.stage} api={route.api} kind={route.kind} name={route.name} apiStage={route.apiStage} />
      {:else if route.view === "apiRequests"}
        <Requests stage={view.stage} api={route.api} kind={route.kind} name={route.name} apiStage={route.apiStage} />
      {:else if route.view === "tables"}
        <Tables stage={view.stage} />
      {:else if route.view === "table"}
        <TableView stage={view.stage} name={route.table} />
      {:else if route.view === "items"}
        <Items stage={view.stage} name={route.table} />
      {:else if route.view === "caches"}
        <Caches stage={view.stage} />
      {:else if route.view === "cache"}
        <CacheView stage={view.stage} arn={route.cache} />
      {:else if route.view === "databases"}
        <Databases stage={view.stage} />
      {:else if route.view === "database"}
        <DatabaseView stage={view.stage} arn={route.database} />
      {:else if route.view === "secrets"}
        <Secrets stage={view.stage} />
      {:else if route.view === "secret"}
        <SecretView stage={view.stage} arn={route.secret} />
      {:else if route.view === "dashboards"}
        <Dashboards stage={view.stage} />
      {:else if route.view === "dashboard"}
        <DashboardView stage={view.stage} name={route.dashboard} />
      {:else if route.view === "logs"}
        <LogPage stage={view.stage} target={route.target} />
      {:else if route.view === "logGroups"}
        <LogGroups stage={view.stage} />
      {:else if route.view === "logGroup"}
        <LogGroup stage={view.stage} group={route.group} stream={route.stream} />
      {/if}
    {/key}
  {/if}
</div>

<style>
  .pane {
    flex: 1;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: auto;
  }
  header {
    position: sticky;
    z-index: 2;
    top: 0;
    flex: none;
    padding: 4px 6px 4px 12px;
    display: flex;
    align-items: center;
    gap: 8px;
    border-bottom: 2px solid transparent;
    background: var(--stage-bg, var(--panel));
    white-space: nowrap;
  }
  small {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .handle {
    cursor: grab;
  }
  /* Marks the view that menus and the sidebar apply to. */
  header.active {
    border-bottom-color: var(--stage-solid, var(--accent));
  }
  strong {
    color: var(--stage, var(--text));
  }
  span {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  button {
    width: 24px;
    height: 24px;
    padding: 0;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
  }
  button:hover {
    background: var(--bg);
  }
</style>
