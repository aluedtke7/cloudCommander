<script lang="ts">
  import { period } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import type { StageFilter } from "./filter.svelte";

  /** How far the numbers and invocations of a stage go back. */
  let { filter }: { filter: StageFilter } = $props();

  const day = 24;
  const ranges = [1, 3, 6, 12, day, 3 * day, 7 * day];
</script>

<label class="chip on">
  {t("filter.range")}
  <select value={String(filter.value?.hours)} onchange={(e) => filter.change({ hours: Number(e.currentTarget.value) })}>
    {#each ranges as hours (hours)}<option value={String(hours)}>{period(hours)}</option>{/each}
  </select>
</label>
