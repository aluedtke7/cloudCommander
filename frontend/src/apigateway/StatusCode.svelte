<script lang="ts">
  import Icon from "../lib/Icon.svelte";

  /** The status of an answer, with a sign for failures. */
  let { status }: { status: number } = $props();

  const look = $derived(status >= 500 ? "bad" : status >= 400 ? "late" : "ok");
</script>

<span class={look}><Icon name={({ bad: "cross", late: "warning", ok: "ok" } as const)[look]} size={12} />{status || "–"}</span>

<style>
  span {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .ok {
    color: var(--ok);
  }
  .late {
    color: var(--warn);
  }
  .bad {
    color: var(--bad);
  }
</style>
