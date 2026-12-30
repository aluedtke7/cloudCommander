<script lang="ts">
  import { onDestroy } from "svelte";
  import type { Match, Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
  import { State } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "./Button.svelte";
  import { counterpart } from "./counterpart";
  import Icon from "./Icon.svelte";
  import { Loader } from "./loader.svelte";
  import { t } from "./preferences.svelte";
  import { routeTo } from "./routes";
  import { stages } from "./stages.svelte";
  import { usePane } from "./workspace.svelte";

  /** Shows the same resource of another stage next to this one. */
  let { stage, resource }: { stage: Stage; resource: Resource } = $props();

  const pane = usePane();
  const others = $derived(
    stages.views.filter((v) => v.stage.id !== stage.id && v.status.state === State.StateSignedIn).map((v) => v.stage),
  );
  const search = new Loader<Match>();
  onDestroy(() => search.cancel());
  let chosen = $state.raw<Stage>();
  const problem = $derived(
    search.error || (chosen && search.value && !search.value.found ? t("compare.none", { name: resource.name, stage: chosen.name }) : ""),
  );

  async function compare(other: Stage) {
    chosen = other;
    await search.load(counterpart(stage, other, resource));
    if (search.value?.found) pane.tab.owner.arrange({ view: routeTo(other.id, search.value.resource) }, "right", pane);
  }
</script>

{#if !pane.tab.split && others.length}
  {#if problem}<span role="alert">{problem}</span>{/if}
  {#if others.length === 1}
    <Button disabled={search.loading} onclick={() => compare(others[0])}>
      <Icon name="split" />{t("compare.with", { stage: others[0].name })}
    </Button>
  {:else}
    <select
      class="control"
      disabled={search.loading}
      aria-label={t("compare.choose")}
      value=""
      onchange={(e) => {
        const other = others.find((s) => s.id === e.currentTarget.value);
        e.currentTarget.value = "";
        if (other) compare(other);
      }}
    >
      <option value="" disabled>{t("compare.choose")}</option>
      {#each others as other (other.id)}<option value={other.id}>{other.name}</option>{/each}
    </select>
  {/if}
{/if}

<style>
  span {
    color: var(--bad);
  }
</style>
