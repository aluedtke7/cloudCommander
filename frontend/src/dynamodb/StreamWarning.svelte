<script lang="ts">
  import type { Details } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
  import { t } from "../lib/preferences.svelte";
  import Warning from "../lib/Warning.svelte";

  /** Names the functions that get to know of a change, because they read the stream of the table. */
  let { details }: { details: Details } = $props();

  const names = $derived((details.table.consumers ?? []).filter((c) => !c.disabled).map((c) => c.name));
</script>

{#if names.length}
  <Warning>{t("items.stream", { names: names.join(", ") })}</Warning>
{:else if details.table.stream && details.consumersError}
  <Warning>{t("items.stream.unknown")}</Warning>
{/if}
