<script lang="ts">
  import type { Alarm } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { dateTime } from "../lib/format";
  import { preferences, t } from "../lib/preferences.svelte";
  import StageTag from "../lib/StageTag.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";

  /** Shows how alarms are doing, of one stage or of several. */
  let { alarms, brief = false }: { alarms: { stage?: Stage; alarm: Alarm }[]; /** Leaves out the time. */ brief?: boolean } = $props();
</script>

<table>
  <thead>
    <tr>
      <th>{t("clusters.name")}</th>
      {#if alarms.some((a) => a.stage)}<th class="stage">Stage</th>{/if}
      <th class="state">{t("executions.status")}</th>
      {#if !brief}<th class="since">{t("checks.since")}</th>{/if}
    </tr>
  </thead>
  <tbody>
    {#each alarms as { stage, alarm } (`${stage?.id}|${alarm.arn}`)}
      <tr title={alarm.reason}>
        <td title={alarm.name}><strong>{alarm.name}</strong></td>
        {#if stage}<td><StageTag {stage} brief /></td>{/if}
        <td><StatusLabel status="alarm.{alarm.state || 'gone'}" /></td>
        {#if !brief}<td>{alarm.since ? dateTime(new Date(alarm.since), preferences.view.activeLanguage) : ""}</td>{/if}
      </tr>
    {/each}
  </tbody>
</table>

<style>
  .stage {
    width: 84px;
  }
  .state {
    width: 118px;
  }
  .since {
    width: 104px;
  }
</style>
