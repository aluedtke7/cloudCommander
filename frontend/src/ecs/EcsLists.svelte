<script lang="ts">
  import Pill from "../lib/Pill.svelte";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import { useNavigation } from "../lib/workspace.svelte";

  /** Switches between the lists of ECS. */
  let { stageId, shown, count }: { stageId: string; shown: "clusters" | "taskDefinitions"; /** Of the entries in the list that is shown. */ count?: number } = $props();

  const navigation = useNavigation();
  const lists = $derived([
    { view: "clusters", label: t("definitions.clusters") },
    { view: "taskDefinitions", label: "Task Definitions" },
  ] as const);
</script>

{#each lists as { view, label } (view)}
  <Pill pressed={view === shown} onclick={() => view !== shown && navigation.go({ stageId, view })}>{label}{#if view === shown && count !== undefined}&nbsp;{number(count)}{/if}</Pill>
{/each}
