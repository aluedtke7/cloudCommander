<script lang="ts">
  import type { Cache } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/elasticache";
  import Icon from "../lib/Icon.svelte";
  import { statusText, toneOf } from "./caches";

  /** Shows the status of a cache. */
  let { cache }: { cache: Cache } = $props();

  const tone = $derived(toneOf(cache));
  const icons = { ok: "ok", run: "refresh", bad: "cross" } as const;
</script>

<span class={tone} title={cache.status}><Icon name={icons[tone]} size={12} />{statusText(cache.status)}</span>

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
