<script lang="ts">
  import type { Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { favourites } from "./favourites.svelte";
  import Icon from "./Icon.svelte";
  import { t } from "./preferences.svelte";

  /** Puts a resource into the sidebar, or takes it out. */
  let { stage, resource }: { stage: Stage; resource: Resource } = $props();

  const on = $derived(favourites.has(stage.id, resource));
  const label = $derived(t(on ? "favourite.remove" : "favourite.add"));
</script>

<button type="button" aria-pressed={on} aria-label={label} title={label} onclick={() => favourites.toggle(stage.id, resource)}>
  <Icon name="star" filled={on} />
</button>

<style>
  button {
    width: 26px;
    height: 26px;
    margin-left: -6px;
    padding: 0;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
    color: var(--muted);
  }
  button[aria-pressed="true"] {
    color: var(--accent);
  }
  button:hover {
    background: var(--selected);
  }
</style>
