<script lang="ts">
  import type { Snippet } from "svelte";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import StageTag from "./StageTag.svelte";

  let {
    stage,
    title,
    children,
    actions,
  }: { stage: Stage; title: string; children?: Snippet; actions?: Snippet } = $props();
</script>

<header>
  <div>
    <h1 {title}>{title}</h1>
    <StageTag {stage} />
    {@render children?.()}
  </div>
  <div class="actions">{@render actions?.()}</div>
</header>

<style>
  header,
  div {
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 10px;
  }
  header {
    flex: none;
    flex-wrap: wrap;
    justify-content: space-between;
  }
  /* The title may be cut, but never the stage. */
  div > :global(*) {
    flex: none;
  }
  div > h1 {
    min-width: 60px;
    flex: 0 1 auto;
    overflow: hidden;
    font-size: var(--title-size);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .actions {
    flex: none;
    gap: 6px;
  }
</style>
