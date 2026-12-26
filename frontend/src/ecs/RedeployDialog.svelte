<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type ServiceDetail } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { nameOf } from "../lib/format";
  import { Loader } from "../lib/loader.svelte";
  import { t } from "../lib/preferences.svelte";
  import { deployedRevisions, revisionsToOffer, serviceState } from "./tasks";

  /** Asks before all tasks of a service are replaced, and with which revision. */
  let {
    stage,
    cluster,
    detail,
    ondeploy,
    onclose,
  }: {
    stage: Stage;
    cluster: string;
    detail: ServiceDetail;
    /** The new deployment has begun. */
    ondeploy: () => void;
    onclose: () => void;
  } = $props();

  const id = $props.id();
  const info = $derived(detail.info);
  const listed = new Loader<string[] | null>();
  untrack(() => listed.load(Service.Revisions(stage.id, info.definition.split(":")[0])));
  onDestroy(() => listed.cancel());

  // Revisions that were deployed before may be inactive by now. They are only offered if AWS does not list the active ones.
  const offered = $derived(revisionsToOffer(listed.error ? deployedRevisions(detail) : [info.definition], listed.value ?? []));
  let chosen = $state<string>();
  const definition = $derived(chosen ?? info.definition);
  const changed = $derived(definition !== info.definition);

  async function run(typed: string) {
    await Service.Redeploy(stage.id, cluster, info.arn, changed ? definition : "", typed);
    ondeploy();
  }
</script>

<ConfirmDialog
  {stage}
  title={t("redeploy.title", { name: info.name })}
  resource={info.name}
  facts={[
    { label: "Cluster", value: nameOf(cluster) },
    { label: t("tasks.definition"), value: changed ? `${info.definition} → ${definition}` : definition },
    { label: t("redeploy.tasks"), value: String(info.desired) },
  ]}
  note={[
    changed ? t("redeploy.change", { definition }) : t("redeploy.note"),
    ...(serviceState(info) === "deploying" ? [t("redeploy.running")] : []),
  ].join(" ")}
  action={t("redeploy.action")}
  {run}
  {onclose}
>
  {#snippet children(running)}
    <div>
      <label for="{id}-revision">{t("redeploy.revision")}</label>
      <select id="{id}-revision" class="control" disabled={running} value={definition} onchange={(e) => (chosen = e.currentTarget.value)}>
        {#each offered as revision (revision)}
          <option value={revision}>{revision}{revision === info.definition ? ` (${t("status.current")})` : ""}</option>
        {/each}
      </select>
      {#if listed.loading}
        <span class="muted" role="status">{t("list.loading")}</span>
      {:else if listed.error}
        <span class="muted" title={listed.error}>{t("revision.unlisted")}</span>
      {/if}
    </div>
  {/snippet}
</ConfirmDialog>

<style>
  div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
  }
  select {
    min-width: 0;
    max-width: 100%;
  }
</style>
