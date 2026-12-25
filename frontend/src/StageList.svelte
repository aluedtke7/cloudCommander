<script lang="ts">
  import { State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import { t } from "./lib/preferences.svelte";
  import { stages } from "./lib/stages.svelte";
  import StageStatus from "./lib/StageStatus.svelte";
  import StageTag from "./lib/StageTag.svelte";

  let { selected = $bindable() }: { selected: string } = $props();
</script>

<h2>{t("shell.stages")}</h2>
{#each stages.views as { stage, status } (stage.id)}
  <button type="button" aria-current={stage.id === selected && "page"} onclick={() => (selected = stage.id)}>
    <StageTag {stage} />
    {#if status.state !== State.StateSignedIn}<StageStatus {status} />{/if}
  </button>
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
  button:hover,
  button[aria-current="page"] {
    background: var(--selected);
  }
</style>
