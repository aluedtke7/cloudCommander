<script lang="ts">
  import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import { period } from "../lib/localized";
  import Pill from "../lib/Pill.svelte";
  import { t } from "../lib/preferences.svelte";
  import { hours } from "./ranges.svelte";
  import { isCustom } from "./widgets";

  /** Lets the user choose the period of a dashboard. */
  let {
    range,
    custom = false,
    small = false,
    onchoose,
    oncustom,
  }: {
    range: Range;
    /** Whether the user is choosing a period by hand. */
    custom?: boolean;
    small?: boolean;
    onchoose: (hours: number) => void;
    /** Without it, only the given periods can be chosen. */
    oncustom?: () => void;
  } = $props();

  const chosen = $derived(custom || isCustom(range) ? 0 : range.hours);
</script>

{#if small}
  <label class="chip on">
    {t("filter.range")}
    <select value={chosen ? String(chosen) : "custom"} onchange={(e) => (e.currentTarget.value === "custom" ? oncustom?.() : onchoose(Number(e.currentTarget.value)))}>
      {#each hours as h (h)}<option value={String(h)}>{period(h)}</option>{/each}
      {#if oncustom}<option value="custom">{t("filter.custom")}</option>{/if}
    </select>
  </label>
{:else}
  <div role="group" aria-label={t("filter.range")}>
    {#each hours as h (h)}<Pill pressed={chosen === h} onclick={() => onchoose(h)}>{t(`range.${h as 1}`)}</Pill>{/each}
    {#if oncustom}<Pill pressed={!chosen} onclick={oncustom}>{t("filter.custom")}</Pill>{/if}
  </div>
{/if}

<style>
  div {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }
</style>
