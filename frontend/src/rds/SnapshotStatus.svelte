<script lang="ts">
  import type { Snapshot } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/rds";
  import Icon from "../lib/Icon.svelte";
  import { snapshotText, snapshotTone } from "./databases";

  /** Shows whether a snapshot is done, and how far it is otherwise. */
  let { snapshot }: { snapshot: Snapshot } = $props();

  const tone = $derived(snapshotTone(snapshot));
  const icons = { ok: "ok", run: "refresh", bad: "cross" } as const;
</script>

<span class={tone} title={snapshot.status}><Icon name={icons[tone]} size={12} />{snapshotText(snapshot)}</span>

<style>
  span {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-weight: 600;
    vertical-align: middle;
  }
  .ok {
    color: var(--ok);
  }
  .bad {
    color: var(--bad);
  }
  .run {
    color: var(--accent);
  }
</style>
