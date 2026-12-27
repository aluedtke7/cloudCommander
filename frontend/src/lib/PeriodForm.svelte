<script lang="ts">
  import Button from "./Button.svelte";
  import { localInput } from "./format";
  import { t } from "./preferences.svelte";

  /** Lets the user choose a period to the minute. It begins with the one that is shown. */
  let { from, to, onapply }: { from: Date; to: Date; onapply: (from: string, to: string) => void } = $props();

  // svelte-ignore state_referenced_locally
  let draft = $state({ from: localInput(from), to: localInput(to) });
  const valid = $derived(new Date(draft.from) <= new Date(draft.to));
</script>

<form
  class="bar"
  onsubmit={(e) => {
    e.preventDefault();
    if (valid) onapply(new Date(draft.from).toISOString(), new Date(draft.to).toISOString());
  }}
>
  <label>{t("filter.from")} <input class="control" type="datetime-local" bind:value={draft.from} /></label>
  <label>{t("filter.to")} <input class="control" type="datetime-local" bind:value={draft.to} /></label>
  <Button type="submit" primary disabled={!valid}>{t("filter.apply")}</Button>
  {#if !valid}<span class="invalid">{t("filter.invalid")}</span>{/if}
</form>

<style>
  .invalid {
    color: var(--bad);
  }
</style>
