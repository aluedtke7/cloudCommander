<script lang="ts">
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import Cluster from "./ecs/Cluster.svelte";
  import Clusters from "./ecs/Clusters.svelte";
  import RevisionView from "./ecs/RevisionView.svelte";
  import ServiceView from "./ecs/ServiceView.svelte";
  import { accountId } from "./lib/format";
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";
  import { shownRoute, stages } from "./lib/stages.svelte";
  import { providePane, type Pane } from "./lib/workspace.svelte";
  import LogGroup from "./logs/LogGroup.svelte";
  import LogGroups from "./logs/LogGroups.svelte";
  import LogPage from "./logs/LogPage.svelte";
  import StagePane from "./StagePane.svelte";
  import Execution from "./stepfunctions/Execution.svelte";
  import Executions from "./stepfunctions/Executions.svelte";
  import StateMachines from "./stepfunctions/StateMachines.svelte";
  import Welcome from "./Welcome.svelte";

  /** Shows the view of a tab, or of one half of it. */
  let { pane }: { pane: Pane } = $props();

  // The parent creates a new view for every pane.
  // svelte-ignore state_referenced_locally
  providePane(pane);

  const route = $derived(shownRoute(pane.navigation.current));
  const view = $derived(stages.views.find((v) => v.stage.id === route?.stageId));
  // Looking at the data of a step does not leave the execution, nor does another stream leave the log group.
  const place = $derived(JSON.stringify({ ...route, data: undefined, stream: undefined }));
</script>

<!-- Menus and the sidebar apply to the half the user has turned to. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="pane" onpointerdowncapture={() => pane.tab.activate(pane)} onfocusincapture={() => pane.tab.activate(pane)}>
  {#if pane.tab.split && view}
    <header class={["stage-" + view.stage.color, { active: pane.tab.pane === pane }]}>
      <strong>{view.stage.name}</strong>
      <span>{accountId(view.stage.accountId)} · {view.stage.region}</span>
      <button type="button" aria-label={t("shell.closeHalf")} title={t("shell.closeHalf")} onclick={() => pane.tab.closePane(pane)}>
        <Icon name="cross" size={12} />
      </button>
    </header>
  {/if}
  {#if !view || !route}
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
        <Execution stage={view.stage} execution={route.execution} data={route.data} />
      {:else if route.view === "clusters"}
        <Clusters stage={view.stage} />
      {:else if route.view === "cluster"}
        <Cluster stage={view.stage} cluster={route.cluster} />
      {:else if route.view === "service"}
        <ServiceView stage={view.stage} cluster={route.cluster} service={route.service} />
      {:else if route.view === "revisions"}
        <RevisionView stage={view.stage} cluster={route.cluster} service={route.service} deployed={route.deployed} />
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
    flex: none;
    padding: 4px 6px 4px 12px;
    display: flex;
    align-items: center;
    gap: 8px;
    border-bottom: 2px solid transparent;
    background: var(--stage-bg);
    white-space: nowrap;
  }
  /* Marks the half that menus and the sidebar apply to. */
  header.active {
    border-bottom-color: var(--stage-solid);
  }
  strong {
    color: var(--stage);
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
