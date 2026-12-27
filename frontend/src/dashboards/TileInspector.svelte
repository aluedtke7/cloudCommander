<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { CancellablePromise } from "@wailsio/runtime";
  import { Service as Catalog, type Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
  import type { Tile, TileKind } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import Button from "../lib/Button.svelte";
  import { Loader } from "../lib/loader.svelte";
  import Pill from "../lib/Pill.svelte";
  import { t } from "../lib/preferences.svelte";
  import { signedInStages, stages } from "../lib/stages.svelte";
  import StageTag from "../lib/StageTag.svelte";
  import { chosenKinds, distinct, kinds, nameOfResource, viewsOf, withKind, withMetric } from "./tiles";

  /** Lets the user change a tile. */
  let { tile, onchange, onremove }: { tile: Tile; onchange: (tile: Tile) => void; onremove: () => void } = $props();

  const id = $props.id();
  const kind = $derived(kinds[tile.kind]);
  const names = new Loader<Resource[]>();
  onDestroy(() => names.cancel());
  $effect(() => {
    const resource = kind?.resource;
    if (!resource) return;
    // A stage that cannot be read must not hide the names of the others.
    const calls = untrack(signedInStages).map((s) => Catalog.Resources(s.id, resource).then((found) => found ?? []).catch((): Resource[] => []));
    untrack(() => names.load(CancellablePromise.all(calls).then((all) => distinct(all.flat()))));
  });
  /** The chosen one may be missing, for example while its stage is signed out. */
  const offered = $derived(distinct([...(tile.resource ? [tile.resource] : []), ...(names.value ?? [])]));

  function toggle(stageId: string) {
    const chosen = tile.stages ?? [];
    // They keep the order of the stages.
    const next = stages.views.map((v) => v.stage.id).filter((s) => (s === stageId ? !chosen.includes(s) : chosen.includes(s)));
    onchange({ ...tile, stages: next });
  }
</script>

<div class="panel">
  <div class="bar"><strong>{t("tile.title")}</strong></div>
  <div class="scroll">
    {#if kind}
      <label for="{id}-kind">{t("tile.kind")}</label>
      <select id="{id}-kind" class="control" value={tile.kind} onchange={(e) => onchange(withKind(tile, e.currentTarget.value as TileKind))}>
        {#each chosenKinds as k (k)}<option value={k}>{t(`tile.${k}`)}</option>{/each}
      </select>
      {#if kind.resource}
        <label for="{id}-resource">{t("tile.resource")}</label>
        <select id="{id}-resource" class="control" value={tile.resource?.name ?? ""} onchange={(e) => onchange({ ...tile, resource: offered.find((r) => r.name === e.currentTarget.value) ?? null })}>
          <option value="" disabled>{t(names.loading ? "list.loading" : "tile.choose")}</option>
          {#each offered as r (r.name)}<option value={r.name}>{nameOfResource(r)}</option>{/each}
        </select>
      {/if}
      <span class="label" id="{id}-stages">Stages</span>
      <div class="stages" role="group" aria-labelledby="{id}-stages">
        {#each stages.views as { stage } (stage.id)}
          <label><input type="checkbox" checked={tile.stages?.includes(stage.id)} onchange={() => toggle(stage.id)} /><StageTag {stage} /></label>
        {/each}
      </div>
      {#if kind.metrics.length}
        <label for="{id}-metric">{t("tile.metric")}</label>
        <select id="{id}-metric" class="control" value={tile.metric} onchange={(e) => onchange(withMetric(tile, e.currentTarget.value))}>
          {#each kind.metrics as m (m)}<option value={m}>{t(`metric.${m as "ready"}`)}</option>{/each}
        </select>
        <span class="label" id="{id}-view">{t("tile.view")}</span>
        <div class="pills" role="group" aria-labelledby="{id}-view">
          {#each viewsOf(tile) as v (v)}<Pill pressed={tile.view === v} onclick={() => onchange({ ...tile, view: v })}>{t(`tile.view.${v as "number"}`)}</Pill>{/each}
        </div>
      {/if}
    {:else}
      <p class="muted">{t("tile.widget.note")}</p>
    {/if}
    <span class="label" id="{id}-width">{t("tile.width")}</span>
    <div class="pills" role="group" aria-labelledby="{id}-width">
      {#each [1, 2, 3, 4] as w (w)}<Pill pressed={tile.width === w} onclick={() => onchange({ ...tile, width: w })}>{w}</Pill>{/each}
    </div>
    {#if kind?.resource}<p class="muted">{t("tile.names")}</p>{/if}
    <div class="remove"><Button danger onclick={onremove}>{t("tile.remove")}</Button></div>
  </div>
</div>

<style>
  .panel {
    flex: 0 0 270px;
    min-width: 0;
  }
  .scroll {
    padding: 12px 14px;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .scroll > label:not(:first-child),
  .label {
    margin-top: 8px;
  }
  .scroll > label,
  .label {
    color: var(--muted);
  }
  select {
    width: 100%;
  }
  .stages {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .stages label {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  input {
    margin: 0;
  }
  .pills {
    display: flex;
    gap: 4px;
  }
  .scroll > p {
    padding: 8px 0 0;
    text-align: left;
  }
  .remove {
    margin-top: 12px;
  }
</style>
