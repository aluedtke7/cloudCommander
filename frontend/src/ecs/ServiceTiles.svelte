<script lang="ts">
  import type { ServiceHealth, ServiceInfo } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Tile from "../lib/Tile.svelte";

  /** The most important numbers of a service. */
  let { info, health, balanced }: { info: ServiceInfo; health: ServiceHealth | undefined; balanced: boolean } = $props();

  const scaling = $derived.by(() => {
    if (health?.maximum != null) return t("service.scaling", { minimum: number(health.minimum ?? 0), maximum: number(health.maximum) });
    return health && !health.scalingError ? t("service.noScaling") : "";
  });
  const percent = (value: number | null | undefined) =>
    value == null ? "–" : `${value.toLocaleString(preferences.view.activeLanguage, { maximumFractionDigits: 0 })} %`;
</script>

<div class="tiles">
  <Tile label={t("service.running")} value={t("service.of", { count: number(info.running), total: number(info.desired) })} note={scaling} />
  <Tile label="CPU" value={percent(health?.cpu)} note={t("service.average")} error={health?.metricsError} />
  <Tile label={t("service.memory")} value={percent(health?.memory)} note={t("service.average")} error={health?.metricsError} />
  {#if balanced}
    <Tile
      label={t("service.targets")}
      value={health && !health.targetsError ? t("service.healthy", { count: number(health.healthy) }) : "–"}
      note={health ? t("service.unhealthy", { count: number(health.unhealthy) }) : ""}
      error={health?.targetsError}
    />
  {/if}
</div>

<style>
  .tiles {
    flex: none;
    display: flex;
    gap: 10px;
  }
</style>
