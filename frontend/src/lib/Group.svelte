<script lang="ts">
  import type { Snippet } from "svelte";

  let { title, children }: { title: string; children: Snippet } = $props();
</script>

<fieldset>
  <legend>{title}</legend>
  {@render children()}
</fieldset>

<style>
  fieldset {
    margin: 0;
    padding: 10px 14px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
  }
  legend {
    padding: 0 4px;
    font-weight: 600;
  }
  /* macOS puts the heading above the box, Classic on its border. */
  :global([data-style="macos"]) legend {
    float: left;
    width: 100%;
    padding: 0 0 4px;
  }
</style>
