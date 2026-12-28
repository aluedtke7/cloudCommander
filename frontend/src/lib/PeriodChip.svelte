<script lang="ts">
  import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
  import { period } from "./localized";
  import { isCustom, periods } from "./period";
  import { t } from "./preferences.svelte";

  /** Lets the user choose a period. For one from – to, it needs a PeriodForm that shares choosing. */
  let {
    range,
    choosing = $bindable(),
    onchange,
  }: {
    range: Range;
    /** Whether the user is choosing a period by hand. */
    choosing: boolean;
    onchange: (range: Range) => void;
  } = $props();

  function choose(value: string) {
    choosing = value === "custom";
    if (!choosing) onchange({ hours: Number(value), from: null, to: null });
  }
</script>

<label class="chip on">
  {t("filter.range")}
  <select value={choosing || isCustom(range) ? "custom" : String(range.hours)} onchange={(e) => choose(e.currentTarget.value)}>
    {#each periods as hours (hours)}<option value={String(hours)}>{period(hours)}</option>{/each}
    <option value="custom">{t("filter.custom")}</option>
  </select>
</label>
