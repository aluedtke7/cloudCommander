<script lang="ts">
  import type { Snippet } from "svelte";
  import type { HTMLButtonAttributes } from "svelte/elements";

  let {
    primary = false,
    danger = false,
    children,
    ...rest
  }: { primary?: boolean; danger?: boolean; children: Snippet } & HTMLButtonAttributes = $props();
</script>

<button type="button" class={{ primary, danger }} {...rest}>{@render children()}</button>

<style>
  button {
    height: var(--control-height);
    padding: 0 13px;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    border: 1px solid var(--line);
    border-radius: var(--radius-control);
    background: var(--field);
    font-weight: 500;
    white-space: nowrap;
  }
  button:not(:disabled):hover {
    border-color: var(--accent);
  }
  button:disabled {
    background: var(--panel);
    color: var(--muted);
  }
  .danger {
    color: var(--bad);
  }
  .primary:not(:disabled) {
    border-color: var(--accent);
    background: var(--accent);
    color: var(--accent-text);
    font-weight: 600;
  }
  .primary.danger:not(:disabled) {
    border-color: var(--bad);
    background: var(--bad);
    color: var(--bg);
  }
</style>
