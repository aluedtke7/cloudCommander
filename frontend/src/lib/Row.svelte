<script lang="ts">
  import type { Snippet } from "svelte";

  /** A label with its control. Without `for`, the label is plain text. */
  let { label, for: id, children }: { label: string; for?: string; children: Snippet } = $props();
</script>

<div>
  {#if id}<label for={id}>{label}</label>{:else}<span>{label}</span>{/if}
  {@render children()}
</div>

<style>
  div {
    min-height: var(--control-height);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  label,
  span {
    flex: none;
  }
</style>
