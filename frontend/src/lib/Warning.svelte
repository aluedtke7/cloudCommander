<script lang="ts">
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";

  /** What the user should know before a change. */
  let { children }: { children: Snippet } = $props();
</script>

<p><Icon name="warning" size={14} /><span>{@render children()}</span></p>

<style>
  p {
    padding: 9px 12px;
    display: flex;
    gap: 9px;
    border: 1px solid var(--warn);
    border-radius: min(var(--radius), 8px);
    background: var(--warn-bg);
    overflow-wrap: anywhere;
  }
  p :global(svg) {
    margin-top: 2px;
    color: var(--warn);
  }
</style>
