<script lang="ts">
  import type { Placement } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr";
  import Icon from "../lib/Icon.svelte";
  import { t } from "../lib/preferences.svelte";
  import { versionName } from "./images";
  import Lag from "./Lag.svelte";

  /** What a stage runs of a repository. Without a placement and an error, it is still being read. */
  let { placement, error }: { placement?: Placement; error?: string } = $props();

  const versions = $derived(placement?.versions ?? []);
  const problem = $derived(error || placement?.error);
</script>

{#if versions.length}
  <span class="versions" title={versions.map(versionName).join("\n")}>
    <span class="name">{versionName(versions[0])}</span>
    {#if versions.length > 1}<span class="muted">+{versions.length - 1}</span>{/if}
    <Lag version={versions[0]} />
    {#if problem}<span class="warn" title={problem}><Icon name="warning" size={12} /></span>{/if}
  </span>
{:else if problem}
  <span class="muted" title={problem}>{t("service.unreadable")}</span>
{:else if placement}
  <span class="muted">{t("placement.none")}</span>
{:else}
  <span class="muted">…</span>
{/if}

<style>
  .versions {
    max-width: 100%;
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .warn {
    display: inline-flex;
    color: var(--warn);
  }
</style>
