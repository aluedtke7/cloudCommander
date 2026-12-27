<script lang="ts">
  import type { Scan } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr";
  import { dateTime } from "../lib/format";
  import type { Key } from "../lib/i18n";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import { scanParts } from "./images";
  import Toned from "./Toned.svelte";

  /** What a scan has found. Without a scan and an error, it is still being read. */
  let { scan, error }: { scan?: Scan | null; error?: string } = $props();

  const note = $derived(
    [scan?.completed && t("scan.completed", { time: dateTime(new Date(scan.completed), preferences.view.activeLanguage) }), scan?.state === "outdated" && t("scan.outdated"), scan?.reason]
      .filter(Boolean)
      .join("\n"),
  );
</script>

{#if error}
  <span class="muted" title={error}>{t("service.unreadable")}</span>
{:else if scan}
  <span class="parts" title={note}>
    {#each scanParts(scan) as { key, count, tone, icon } (key)}
      <Toned {tone} {icon} text={t(key as Key, { count: number(count) })} />
    {/each}
  </span>
{:else}
  <span class="muted">…</span>
{/if}

<style>
  .parts {
    display: inline-flex;
    gap: 10px;
  }
</style>
