<script lang="ts">
  import type { Snippet } from "svelte";

  /** A small button that stays pressed, to choose one of several. */
  let { pressed, title, onclick, children }: { pressed: boolean; title?: string; onclick: () => void; children: Snippet } = $props();
</script>

<button type="button" aria-pressed={pressed} {title} {onclick}>{@render children()}</button>

<style>
  button {
    padding: 3px 8px;
    display: flex;
    align-items: center;
    gap: 5px;
    border: 1px solid var(--line);
    border-radius: var(--radius-control);
    background: var(--field);
    white-space: nowrap;
  }
  button[aria-pressed="true"] {
    border-color: var(--accent);
    background: var(--selected);
  }
</style>
