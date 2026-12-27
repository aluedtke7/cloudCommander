<script lang="ts">
  import Icon, { type IconName } from "../lib/Icon.svelte";
  import type { Tone } from "./images";

  /** A text whose importance shows in its color and its icon. */
  let { tone, icon, text }: { tone: Tone; icon?: IconName; text: string } = $props();
</script>

<span class={tone}>{#if icon}<Icon name={icon} size={12} />{/if}{text}</span>

<style>
  span {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .bad {
    color: var(--bad);
  }
  .warn {
    color: var(--warn);
  }
  .ok {
    color: var(--ok);
  }
</style>
