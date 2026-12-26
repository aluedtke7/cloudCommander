<script lang="ts">
  import type { ServiceHealth, ServiceInfo } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";

  /** The most important numbers of a service. */
  let { info, health, balanced }: { info: ServiceInfo; health: ServiceHealth | undefined; balanced: boolean } = $props();

  const percent = (value: number | null | undefined) =>
    value == null ? "–" : `${value.toLocaleString(preferences.view.activeLanguage, { maximumFractionDigits: 0 })} %`;
</script>

{#snippet tile(label: string, value: string, note: string, error = "")}
  <div class="tile" title={error}>
    <span>{label}</span>
    <strong>{value}</strong>
    <small>{error ? t("service.unreadable") : note}</small>
  </div>
{/snippet}

<div class="tiles">
  {@render tile(
    t("service.running"),
    t("service.of", { count: number(info.running), total: number(info.desired) }),
    health?.maximum != null
      ? t("service.scaling", { minimum: number(health.minimum ?? 0), maximum: number(health.maximum) })
      : health && !health.scalingError
        ? t("service.noScaling")
        : "",
  )}
  {@render tile("CPU", percent(health?.cpu), t("service.average"), health?.metricsError)}
  {@render tile(t("service.memory"), percent(health?.memory), t("service.average"), health?.metricsError)}
  {#if balanced}
    {@render tile(
      t("service.targets"),
      health && !health.targetsError ? t("service.healthy", { count: number(health.healthy) }) : "–",
      health ? t("service.unhealthy", { count: number(health.unhealthy) }) : "",
      health?.targetsError,
    )}
  {/if}
</div>

<style>
  .tiles {
    flex: none;
    display: flex;
    gap: 10px;
  }
  .tile {
    flex: 1;
    min-width: 0;
    padding: 10px 14px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
  }
  span,
  small {
    min-height: 1.45em;
    color: var(--muted);
  }
  strong {
    font-size: var(--title-size);
    line-height: 1.3;
  }
</style>
