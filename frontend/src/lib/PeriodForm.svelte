<script lang="ts">
  import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
  import Button from "./Button.svelte";
  import { localInput } from "./format";
  import { boundsOf, endOfMinute, isCustom } from "./period";
  import { t } from "./preferences.svelte";

  /** Lets the user choose a period to the minute, once they want to. It begins with the one that is shown. */
  let { range, choosing = $bindable(), onchange }: { range: Range; choosing: boolean; onchange: (range: Range) => void } = $props();

  // Only another period may replace what the user has typed, not another object with the same one.
  const { hours, from, to } = $derived(range);
  const shown = $derived(boundsOf({ hours, from, to }, Date.now()));
  let begin = $derived(localInput(shown.from));
  let end = $derived(localInput(shown.to));
  const valid = $derived(new Date(begin) <= new Date(end));

  function apply(e: SubmitEvent) {
    e.preventDefault();
    if (!valid) return;
    choosing = false;
    onchange({ hours, from: new Date(begin).toISOString(), to: endOfMinute(end) });
  }
</script>

{#if choosing || isCustom(range)}
  <form class="bar" onsubmit={apply}>
    <label>{t("filter.from")} <input class="control" type="datetime-local" bind:value={begin} /></label>
    <label>{t("filter.to")} <input class="control" type="datetime-local" bind:value={end} /></label>
    <Button type="submit" primary disabled={!valid}>{t("filter.apply")}</Button>
    {#if !valid}<span class="invalid">{t("filter.invalid")}</span>{/if}
  </form>
{/if}

<style>
  form {
    flex: none;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .invalid {
    color: var(--bad);
  }
</style>
