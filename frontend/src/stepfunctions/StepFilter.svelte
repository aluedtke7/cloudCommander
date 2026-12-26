<script lang="ts" module>
  import type { Listed, Notable } from "./tasks";

  export type StepSelection = "all" | "ecs" | "failed";

  export function filtered(filter: StepSelection, states: Listed[], notable: Notable): Listed[] {
    return filter === "all" ? states : notable[filter];
  }
</script>

<script lang="ts">
  import Pill from "../lib/Pill.svelte";
  import { t } from "../lib/preferences.svelte";

  /** Chooses which steps to show. */
  let {
    states,
    notable,
    filter = $bindable(),
  }: { states: Listed[]; notable: Notable; filter: StepSelection } = $props();
</script>

<div role="group" aria-label={t("flow.filter")}>
  {#each ["all", "ecs", "failed"] as const as key (key)}
    <Pill pressed={filter === key} onclick={() => (filter = key)}>
      {t(`flow.filter.${key}`)}
      {filtered(key, states, notable).length}
    </Pill>
  {/each}
</div>

<style>
  div {
    display: flex;
    gap: 5px;
  }
</style>
