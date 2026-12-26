<script lang="ts">
  import type { Snippet } from "svelte";
  import { preferences } from "./preferences.svelte";

  let { title, children }: { title: string; children: Snippet } = $props();
  const id = $props.id();
</script>

<!-- macOS puts the heading above the box, Classic on its border. -->
{#if preferences.view.activeStyle === "macos"}
  <div class="group" role="group" aria-labelledby={id}>
    <h2 {id}>{title}</h2>
    <div class="box rows">{@render children()}</div>
  </div>
{:else}
  <fieldset class="box">
    <legend>{title}</legend>
    <!-- WebKit stretches a legend across the border if the fieldset itself is a flexbox. -->
    <div class="content">{@render children()}</div>
  </fieldset>
{/if}

<style>
  .group {
    display: flex;
    flex-direction: column;
    gap: 7px;
  }
  h2 {
    margin-left: 4px;
    font-size: inherit;
  }
  .box {
    margin: 0;
    padding: 10px 14px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
  }
  .content {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  /* Like a grouped form of macOS: rows with a line in between and small controls. */
  .rows {
    --control-height: 24px;
    padding: 0 14px;
  }
  .rows > :global(*) {
    padding: 8px 0;
  }
  .rows > :global(* + *) {
    border-top: 1px solid var(--line);
  }
  legend {
    padding: 0 4px;
    font-weight: 600;
  }
</style>
