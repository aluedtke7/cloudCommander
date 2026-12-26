<script lang="ts">
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { accountId } from "./format";

  /** Brief leaves out the account. */
  let { stage, brief = false }: { stage: Stage; brief?: boolean } = $props();
</script>

<span class="tag">
  <strong class="stage-{stage.color}">{stage.name}</strong>
  {#if !brief}<small>({accountId(stage.accountId)})</small>{/if}
</span>

<style>
  .tag {
    min-width: 0;
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  strong {
    padding: 0 8px;
    overflow: hidden;
    border-radius: var(--radius-control);
    background: var(--stage-bg);
    color: var(--stage);
    font-weight: 700;
    letter-spacing: 0.02em;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  small {
    flex: none;
    font-size: 11px;
  }
</style>
