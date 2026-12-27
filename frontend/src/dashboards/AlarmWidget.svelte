<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Widget } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { Polled } from "../lib/polled.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import AlarmTable from "./AlarmTable.svelte";

  let { stage, widget, round }: { stage: Stage; widget: Widget; round: number } = $props();

  const alarms = new Polled(
    () => Service.Alarms(stage.id, widget.alarms),
    () => 60_000,
  );
  onDestroy(() => alarms.stop());
  $effect(() => {
    void round;
    untrack(() => alarms.refresh());
  });
</script>

<div class="scroll">
  {#if alarms.error}<Problem error={alarms.error} retry={() => alarms.refresh()} />{/if}
  {#if alarms.value}
    <AlarmTable alarms={alarms.value.map((alarm) => ({ alarm }))} />
  {:else if !alarms.error}
    <p>{t("list.loading")}</p>
  {/if}
</div>
