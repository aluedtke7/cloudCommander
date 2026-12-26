<script lang="ts">
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import Icon from "./lib/Icon.svelte";
  import { navigation, serviceOf, type Route } from "./lib/navigation.svelte";
  import { t } from "./lib/preferences.svelte";
  import { stages } from "./lib/stages.svelte";
  import StageStatus from "./lib/StageStatus.svelte";
  import StageTag from "./lib/StageTag.svelte";

  let { current }: { current: Route | undefined } = $props();
</script>

<h2>{t("shell.stages")}</h2>
{#each stages.views as { stage, status } (stage.id)}
  {const here = $derived(stage.id === current?.stageId)}
  <button
    type="button"
    aria-current={here && current?.view === "stage" && "page"}
    onclick={() => navigation.go({ stageId: stage.id, view: "stage" })}
  >
    <StageTag {stage} />
    {#if status.state !== State.StateSignedIn}<StageStatus {status} />{/if}
  </button>
  <div class="services">
    <button
      type="button"
      aria-current={here && serviceOf(current?.view) === "stepfunctions" && "page"}
      onclick={() => navigation.go({ stageId: stage.id, view: "stateMachines" })}
    >
      <Icon name="flow" />Step Functions
    </button>
    <button
      type="button"
      aria-current={here && serviceOf(current?.view) === "ecs" && "page"}
      onclick={() => navigation.go({ stageId: stage.id, view: "clusters" })}
    >
      <Icon name="box" />ECS
    </button>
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
  /* Indented, so it is clear which stage a service belongs to. */
  .services {
    margin: 0 0 8px 16px;
  }
  .services button {
    flex-direction: row;
    align-items: center;
    gap: 9px;
  }
  button:hover,
  button[aria-current="page"] {
    background: var(--selected);
  }
</style>
