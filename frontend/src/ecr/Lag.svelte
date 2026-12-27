<script lang="ts">
  import type { Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import Toned from "./Toned.svelte";

  /** How far an image is behind the newest one that a stage runs. It shows nothing if there is no difference. */
  let { version }: { version: Version } = $props();
</script>

{#if !version.digest}
  <span class="muted" title={t("placement.unknown.note")}>{t("placement.unknown")}</span>
{:else if version.behind}
  <span title={t(version.byTag ? "placement.byTag" : "placement.behind.note")}><Toned tone="warn" icon="clock" text={t("placement.behind", { count: number(version.behind) })} /></span>
{:else if version.byTag}
  <span class="muted" title={t("placement.byTag")}>≈</span>
{/if}
