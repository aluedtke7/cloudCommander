<script lang="ts">
  import type { Snippet } from "svelte";

  /** A label with its control. Without `for`, the label is plain text. */
  let {
    label,
    note = "",
    for: id,
    labelId,
    noteId,
    children,
  }: {
    label: string;
    /** Explains the setting below its label. */
    note?: string;
    for?: string;
    labelId?: string;
    noteId?: string;
    children: Snippet;
  } = $props();
</script>

<div class="row">
  <div class="text">
    {#if id}<label for={id}>{label}</label>{:else}<span id={labelId}>{label}</span>{/if}
    {#if note}<p id={noteId}>{note}</p>{/if}
  </div>
  {@render children()}
</div>

<style>
  .row {
    min-height: var(--control-height);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .text {
    flex: 0 1 auto;
  }
  /* A value may wrap, a short label may not. */
  label,
  span {
    white-space: nowrap;
  }
  p {
    color: var(--muted);
    font-size: var(--note-size);
  }
</style>
