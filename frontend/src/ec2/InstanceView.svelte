<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Console, type Series } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ec2";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { lasted, number, percent } from "../lib/localized";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import Sparkline from "../lib/Sparkline.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import Tile from "../lib/Tile.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { changes } from "./changes.svelte";
  import CheckSummary from "./CheckSummary.svelte";
  import ConsolePanel from "./ConsolePanel.svelte";
  import InstanceActions from "./InstanceActions.svelte";
  import { isChanging, volumeText } from "./instances";

  /** The name is the one from the list. Several instances may share the one in their tag. */
  let { stage, instance: id, name }: { stage: Stage; instance: string; name: string } = $props();

  const details = new Polled(
    () => Service.Details(stage.id, id),
    (d) => changes.pause(!!d && isChanging(d.instance)),
  );
  const activity = new Polled(
    () => Service.Activity(stage.id, id),
    () => 300_000, // AWS charges for every number
  );
  const output = new Loader<Console>();
  const readOutput = () => output.load(Service.Console(stage.id, id), true);
  function refresh() {
    details.refresh();
    activity.refresh();
    readOutput();
  }
  untrack(refresh);
  onDestroy(() => {
    details.stop();
    activity.stop();
    output.cancel();
  });

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(details.value);
  const i = $derived(d?.instance);
  const at = (time: string | null) => (time ? dateTime(new Date(time), language) : "");
  /** Says when a number is from. */
  const noteOf = (series: Series | null | undefined) => (series?.at ? t("instance.at", { time: new Date(series.at).toLocaleTimeString(language, { hour: "2-digit", minute: "2-digit" }) }) : series ? t("instance.noData") : "");
  const network = $derived([i?.privateIp, i && (i.publicIp ? t("instance.publicIp", { ip: i.publicIp }) : t("instance.noPublicIp")), d?.zone].filter(Boolean).join(", "));

  /** Whether the console output takes the place of everything else. */
  let expanded = $state(false);
</script>

<div class="view">
  <ViewHeader {stage} title={name} resource={resourceOf({ stageId: stage.id, view: "instance", instance: id, name })}>
    {#if i}<StatusLabel status="instance.{i.state}" title={d?.reason} />{/if}
    {#snippet actions()}
      {#if d}<InstanceActions {stage} details={d} onchange={() => details.refresh()} />{/if}
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if d && i}
    {#if !expanded}
      <div class="tiles">
        <Tile label="CPU" value={percent(activity.value?.cpu.latest)} note={noteOf(activity.value?.cpu)} error={activity.error}>
          {#if activity.value?.cpu.latest != null}<Sparkline values={activity.value.cpu.history ?? []} most={100} label={t("instance.cpu.history")} width={84} />{/if}
        </Tile>
        <Tile
          label={t("service.memory")}
          value={percent(activity.value?.memory?.latest)}
          note={activity.value && !activity.value.memory ? t("instance.noAgent") : noteOf(activity.value?.memory)}
          hint={activity.value && !activity.value.memory ? t("instance.noAgent.note") : undefined}
          error={activity.error || activity.value?.memoryError}
        >
          {#if activity.value?.memory?.latest != null}<Sparkline values={activity.value.memory.history ?? []} most={100} label={t("instance.memory.history")} width={84} />{/if}
        </Tile>
      </div>
      <div class="panel checks">
        <div class="bar"><strong>{t("checks.title")}</strong><CheckSummary checks={i.checks} error={d.checksError} /></div>
        {#if i.checks?.length}
          <table>
            <thead>
              <tr>
                <th>{t("checks.check")}</th>
                <th>{t("checks.result")}</th>
                <th>{t("checks.since")}</th>
              </tr>
            </thead>
            <tbody>
              {#each i.checks as check (check.kind)}
                <tr>
                  <td title={t(`check.${check.kind as "system"}.note`)}>{t(`check.${check.kind as "system"}`)}</td>
                  <td><StatusLabel status="check.{check.state}" /></td>
                  <td>{check.since ? `${at(check.since)}, ${lasted({ started: check.since, stopped: null })}` : ""}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        {:else if i.state !== "running"}
          <p>{t("checks.none")}</p>
        {/if}
      </div>
      <div class="panel config">
        <div class="bar"><strong>{t("service.config")}</strong></div>
        <dl class="scroll">
          <dt>{t("instance.id")}</dt>
          <dd>{i.id}</dd>
          <dt>{t("instance.type")}</dt>
          <dd title={d.hardwareError}>
            {[i.type, d.hardware && `${number(d.hardware.vcpu)} vCPU, ${number(d.hardware.memory / 1024)} GB`, i.architecture, d.spot && "Spot"].filter(Boolean).join(", ")}
          </dd>
          <dt>{t("instance.network")}</dt>
          <dd title={[d.vpc, d.subnet].filter(Boolean).join(", ")}>{network}</dd>
          {#if i.group}
            <dt>{t("instance.group")}</dt>
            <dd>Auto Scaling Group {i.group}</dd>
          {/if}
          <dt>{t("instance.image")}</dt>
          <dd title={d.imageError || d.imageId}>{d.image ? [d.image.name, d.image.created && at(d.image.created)].filter(Boolean).join(", ") : d.imageId}</dd>
          <dt>{t("instance.system")}</dt>
          <dd>{d.platform}</dd>
          <dt>Security Groups</dt>
          <dd>{d.securityGroups?.join(", ") || "–"}</dd>
          <dt>{t("instance.profile")}</dt>
          <dd>{d.profile || "–"}</dd>
          <dt>Volumes</dt>
          <dd>
            {#each d.volumes ?? [] as v (v.id)}
              <div title={v.id}>{v.device}: {volumeText(v, language)}, {t(v.encrypted ? "volume.encrypted" : "volume.open")}</div>
            {:else}
              <span class="muted" title={d.volumesError}>{d.volumesError ? t("service.unreadable") : "–"}</span>
            {/each}
            {#if d.hardware?.instanceStore}<div>{t("instance.store")}</div>{/if}
          </dd>
          {#if d.key}
            <dt>{t("instance.key")}</dt>
            <dd>{d.key}</dd>
          {/if}
          <dt>{t("instance.launched")}</dt>
          <dd>{at(i.launched)}</dd>
          {#if i.tags?.length}
            <dt>Tags</dt>
            <dd>{#each i.tags as tag (tag.key)}<div>{tag.key} = {tag.value}</div>{/each}</dd>
          {/if}
        </dl>
      </div>
    {/if}
    <div class={["console", { expanded }]}><ConsolePanel {output} bind:expanded retry={readOutput} /></div>
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
    overflow: auto;
  }
  .tiles {
    flex: none;
    display: flex;
    gap: 10px;
  }
  .checks {
    flex: none;
  }
  .checks p {
    padding: 10px 14px;
    color: var(--muted);
  }
  .config {
    flex: 1 1 0;
    min-height: 170px;
  }
  .console {
    flex: 1 1 0;
    min-height: 180px;
    display: flex;
  }
  dl {
    margin: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: auto 1fr;
    align-content: start;
    gap: 5px 14px;
    user-select: text;
    -webkit-user-select: text;
  }
  dt {
    color: var(--muted);
  }
  dd {
    min-width: 0;
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
