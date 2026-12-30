<script lang="ts">
  import type { Snippet } from "svelte";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import type { Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
  import ConsoleButton from "./ConsoleButton.svelte";
  import type { ConsolePlace } from "./consoleLinks";
  import CompareWith from "./CompareWith.svelte";
  import { routeTo } from "./routes";
  import Star from "./Star.svelte";
  import StageTag from "./StageTag.svelte";
  import { usePane } from "./workspace.svelte";

  let {
    stage,
    title,
    resource,
    place = resource && routeTo(stage.id, resource),
    children,
    actions,
  }: {
    stage: Stage;
    title: string;
    /** What the view is about, if it can be a favourite and exist in other stages. */
    resource?: Resource;
    /** What to open in the AWS console, by default the resource. Null if the view has a button of its own for that. */
    place?: ConsolePlace | null;
    children?: Snippet;
    actions?: Snippet;
  } = $props();

  const { tab } = usePane();
</script>

<header>
  <div>
    <h1>{title}</h1>
    {#if resource}<Star {stage} {resource} />{/if}
    <!-- In a split tab, every view has a header with the stage. -->
    {#if !tab.split}<StageTag {stage} />{/if}
    {@render children?.()}
  </div>
  <div class="actions">
    {#if resource}<CompareWith {stage} {resource} />{/if}
    {@render actions?.()}
    {#if place}<ConsoleButton {stage} {place} />{/if}
  </div>
</header>

<style>
  header,
  div {
    min-width: 0;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
  }
  header {
    flex: none;
    justify-content: space-between;
  }
  /* What does not fit moves to the next line, nothing is cut. */
  div > :global(*) {
    max-width: 100%;
    flex: none;
  }
  div > h1 {
    font-size: var(--title-size);
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .actions {
    flex: 0 1 auto; /* wraps in a narrow view */
    gap: 6px;
  }
</style>
