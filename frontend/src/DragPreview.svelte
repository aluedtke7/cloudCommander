<script lang="ts">
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";
  import StageTag from "./lib/StageTag.svelte";
  import { drag } from "./lib/drag.svelte";
  import type { Description } from "./lib/tabs";

  /** Shows what the user drags, and where it would go. */
  let { title, icon: ownIcon, stages }: Description = $props();

  const target = $derived(drag.target);
  /** A pane changes its place, everything else is copied. */
  const moving = $derived(!!drag.item && "pane" in drag.item);
  const label = $derived(t(moving ? `move.${target?.side ?? "here"}` : `drag.${target?.side ?? "here"}`));
  const icons = { left: "split", right: "split", top: "splitDown", bottom: "splitDown", here: "plus" } as const;
  const icon = $derived(moving && !target?.side ? "swap" : icons[target?.side ?? "here"]);
</script>

<!-- Covers the window, so that nothing below reacts to the pointer. -->
<div class={["drag", { accepted: target, moving }]} aria-hidden="true">
  {#if target}
    {const { x, y, width, height } = $derived(target.area)}
    <div class="target" style:left="{x}px" style:top="{y}px" style:width="{width}px" style:height="{height}px">
      <strong><Icon name={icon} />{label}</strong>
    </div>
  {/if}
  <div class="ghost" style:left="{drag.at.x + 10}px" style:top="{drag.at.y + 6}px">
    <Icon name={ownIcon} /><span>{title}</span>
    {#each stages as stage (stage.id)}<StageTag {stage} brief />{/each}
  </div>
</div>

<style>
  .drag {
    position: fixed;
    z-index: 20;
    inset: 0;
    pointer-events: none;
  }
  .target {
    position: absolute;
    box-sizing: border-box;
    display: grid;
    place-items: center;
    border: 2px solid var(--accent);
    border-radius: var(--radius-panel);
    background: color-mix(in srgb, var(--accent) 16%, transparent);
  }
  strong,
  .ghost {
    display: flex;
    align-items: center;
    gap: 7px;
    border: 1px solid var(--line);
    background: var(--bg);
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.25);
    white-space: nowrap;
  }
  strong {
    padding: 8px 14px;
    border-radius: var(--radius);
  }
  .ghost {
    position: absolute;
    max-width: 320px;
    height: 28px;
    padding: 0 12px;
    border-radius: var(--radius-control);
    font-weight: 600;
    opacity: 0.9;
  }
  .ghost span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  :global(body:has(.drag)) {
    cursor: not-allowed;
  }
  :global(body:has(.drag.accepted)) {
    cursor: copy;
  }
  :global(body:has(.drag.accepted.moving)) {
    cursor: grabbing;
  }
</style>
