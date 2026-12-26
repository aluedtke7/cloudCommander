<script lang="ts">
  import AddStage from "./AddStage.svelte";
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import ClassicShell from "./ClassicShell.svelte";
  import MacShell from "./MacShell.svelte";
  import SettingsWindow from "./SettingsWindow.svelte";
  import StagePane from "./StagePane.svelte";
  import UpdateWindow from "./UpdateWindow.svelte";
  import Welcome from "./Welcome.svelte";
  import Cluster from "./ecs/Cluster.svelte";
  import Clusters from "./ecs/Clusters.svelte";
  import RevisionView from "./ecs/RevisionView.svelte";
  import ServiceView from "./ecs/ServiceView.svelte";
  import { navigation, type Route } from "./lib/navigation.svelte";
  import { preferences } from "./lib/preferences.svelte";
  import { stages } from "./lib/stages.svelte";
  import LogPage from "./logs/LogPage.svelte";
  import Execution from "./stepfunctions/Execution.svelte";
  import Executions from "./stepfunctions/Executions.svelte";
  import StateMachines from "./stepfunctions/StateMachines.svelte";

  const Shell = $derived(preferences.view.activeStyle === "macos" ? MacShell : ClassicShell);
  // The stage may have been removed since the user has been there.
  const view = $derived(stages.views.find((v) => v.stage.id === navigation.current?.stageId) ?? stages.views[0]);
  const route = $derived<Route | undefined>(
    navigation.current?.stageId === view?.stage.id ? navigation.current : view && { stageId: view.stage.id, view: "stage" },
  );
  // Looking at the data of a step does not leave the execution.
  const place = $derived(JSON.stringify({ ...route, data: undefined }));
</script>

{#if location.hash.startsWith("#settings")}
  <SettingsWindow />
{:else if location.hash === "#addStage"}
  <AddStage />
{:else if location.hash === "#update"}
  <UpdateWindow />
{:else}
  <Shell {route}>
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
        {/if}
      {/key}
    {/if}
  </Shell>
{/if}
