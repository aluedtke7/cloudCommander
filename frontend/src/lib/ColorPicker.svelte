<script lang="ts">
  import { Color } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import type { Key } from "./i18n";
  import Icon from "./Icon.svelte";
  import { t } from "./preferences.svelte";

  let { value, onchange }: { value: Color; onchange: (color: Color) => void } = $props();

  const colors = [Color.ColorTeal, Color.ColorOrange, Color.ColorBlue, Color.ColorViolet, Color.ColorGray];
  const name = (color: Color) => t(`color.${color}` as Key);
</script>

<div role="radiogroup" aria-label={t("stage.color")}>
  {#each colors as color (color)}
    <button
      type="button"
      role="radio"
      class="stage-{color}"
      aria-checked={color === value}
      aria-label={name(color)}
      title={name(color)}
      onclick={() => onchange(color)}>{#if color === value}<Icon name="ok" size={12} />{/if}</button
    >
  {/each}
  <span>{name(value)}</span>
</div>

<style>
  div {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  button {
    width: 24px;
    height: 24px;
    padding: 0;
    display: grid;
    place-items: center;
    border: 2px solid transparent;
    border-radius: var(--radius-control);
    background: var(--stage-solid);
    background-clip: padding-box;
    color: #ffffff;
  }
  button[aria-checked="true"] {
    border-color: var(--text);
  }
  span {
    min-width: 46px;
    color: var(--muted);
  }
</style>
