<script lang="ts">
  import { path } from "./format";

  /** Says where something belongs. If there is no room, the last part stays readable longest. */
  let { parts }: { parts: string[] } = $props();
</script>

<span class="path" title={path(parts)}>
  {#if parts.length > 1}<span class="start">{path(parts.slice(0, -1))}</span><span>&nbsp;›&nbsp;</span>{/if}<span class="last">{parts.at(-1)}</span>
</span>

<style>
  .path {
    min-width: 0;
    max-width: 100%;
    display: inline-flex;
    color: var(--muted);
    white-space: nowrap;
  }
  .start,
  .last {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .start {
    min-width: 0;
    flex: 0 1000 auto;
  }
  .last {
    min-width: 0;
    flex: 0 1 auto;
  }
</style>
