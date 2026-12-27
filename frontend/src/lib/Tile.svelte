<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "./preferences.svelte";

  /** An important number, with a note or the reason why it is missing. */
  let {
    label,
    value,
    note,
    error = "",
    hint,
    bad = false,
    children,
  }: { label: string; value: string; note: string; error?: string; /** Explains the note. */ hint?: string; bad?: boolean; children?: Snippet } = $props();
</script>

<div class="tile" title={error || hint}>
  <div>
    <span>{label}</span>
    <strong class={{ bad }}>{value}</strong>
    <small>{error ? t("service.unreadable") : note}</small>
  </div>
  {@render children?.()}
</div>

<style>
  .tile {
    flex: 1;
    min-width: 0;
    padding: 10px 14px;
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 8px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
  }
  .tile > div {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  span,
  small {
    min-height: 1.45em;
    color: var(--muted);
  }
  strong {
    font-size: var(--title-size);
    line-height: 1.3;
  }
  .bad {
    color: var(--bad);
  }
</style>
