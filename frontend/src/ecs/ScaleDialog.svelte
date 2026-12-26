<script lang="ts">
  import { Service, type ServiceHealth, type ServiceInfo } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { nameOf } from "../lib/format";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";

  /** Asks how many tasks of a service should run. */
  let {
    stage,
    cluster,
    info,
    health,
    onscale,
    onclose,
  }: {
    stage: Stage;
    cluster: string;
    info: ServiceInfo;
    health: ServiceHealth | undefined;
    /** The number has been changed. */
    onscale: () => void;
    onclose: () => void;
  } = $props();

  const id = $props.id();
  /** The most tasks AWS allows for a service. */
  const most = 5000;
  // The number the user begins with. It must not change while the service is refreshed.
  // svelte-ignore state_referenced_locally
  let count = $state<number | null | undefined>(info.desired);
  const valid = $derived(Number.isInteger(count) && count! >= 0 && count! <= most);
  const changed = $derived(valid && count !== info.desired);

  const note = $derived.by(() => {
    if (!changed) return t("scale.choose");
    const difference = count! - info.running;
    return [
      ...(count === 0 ? [t("scale.none")] : []),
      ...(difference < 0 ? [t(difference === -1 ? "scale.fewerOne" : "scale.fewer", { count: number(-difference) })] : []),
      ...(difference > 0 ? [t(difference === 1 ? "scale.moreOne" : "scale.more", { count: number(difference) })] : []),
      ...(health?.maximum != null
        ? [t("scale.auto", { minimum: number(health.minimum ?? 0), maximum: number(health.maximum) })]
        : []),
    ].join(" ") || t("scale.same");
  });

  async function run(typed: string) {
    await Service.Scale(stage.id, cluster, info.arn, count!, typed);
    onscale();
  }
</script>

<ConfirmDialog
  {stage}
  title={t("scale.title", { name: info.name })}
  resource={info.name}
  facts={[
    { label: "Cluster", value: nameOf(cluster) },
    { label: t("redeploy.tasks"), value: changed ? `${number(info.desired)} → ${number(count!)}` : number(info.desired) },
    { label: t("service.running"), value: number(info.running) },
  ]}
  {note}
  action={!changed ? t("scale.action") : count === 1 ? t("scale.toOne") : t("scale.to", { count: number(count!) })}
  valid={changed}
  {run}
  {onclose}
>
  {#snippet children(running)}
    <div>
      <label for="{id}-count">{t("scale.count")}</label>
      <input id="{id}-count" class="control" type="number" min="0" max={most} step="1" required disabled={running} bind:value={count} />
    </div>
  {/snippet}
</ConfirmDialog>

<style>
  div {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  input {
    width: 90px;
  }
</style>
