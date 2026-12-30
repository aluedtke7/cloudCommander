<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind, Service, type Parameter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { dateTime, roleOf } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import Pill from "../lib/Pill.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import { signedInStages, stages } from "../lib/stages.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { changes } from "./changes.svelte";
  import { filterOf } from "./filter";
  import { isOfKind, matches, treeRows } from "./parameters";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const list = new Polled(
    () => Service.Parameters(stage.id),
    () => changes.listPause(),
  );
  untrack(() => {
    filter.load();
    list.refresh();
  });
  onDestroy(() => {
    list.stop();
    beside.stop();
  });

  // Another view has changed one of them.
  let seen = changes.count;
  $effect(() => {
    if (changes.count === seen) return;
    seen = changes.count;
    untrack(() => list.refresh());
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(list.value?.parameters ?? []);
  const matching = $derived(filter.value ? all.filter((p) => matches(p, filter.value!, stages.now)) : []);
  const kinds = $derived(
    [Kind.KindSecret, Kind.KindRecent]
      .map((kind) => ({ kind, count: all.filter((p) => isOfKind(p, kind, stages.now)).length }))
      .filter(({ kind, count }) => count || filter.value?.kinds?.includes(kind)),
  );
  /** What the user looks for must not stay hidden in a closed folder. */
  const filtered = $derived(!!filter.value?.search.trim() || !!filter.value?.kinds?.length);
  const rows = $derived(
    filter.value?.flat
      ? matching.map((parameter) => ({ parameter, label: parameter.name, depth: 0 }))
      : treeRows(matching, (folder) => filtered || !!filter.value?.open?.includes(folder)),
  );
  const visible = $derived(rows.slice(0, limit));
  const others = $derived(signedInStages().filter((s) => s.id !== stage.id));

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "parameter" ? route.parameter : "";
  });
  const routeOf = ({ name }: Parameter): Route => ({ stageId: stage.id, view: "parameter", parameter: name });
  const beside = new BesideList(pane, () => shown, () => visible.flatMap((row) => ("parameter" in row ? [row.parameter] : [])), (p) => p.name, routeOf);

  function toggle(kind: Kind) {
    const old = filter.value!.kinds ?? [];
    filter.change({ kinds: old.includes(kind) ? old.filter((other) => other !== kind) : [...old, kind] });
  }

  function toggleFolder(folder: string) {
    if (filtered) return;
    const old = filter.value!.open ?? [];
    filter.change({ open: old.includes(folder) ? old.filter((other) => other !== folder) : [...old, folder] });
  }
</script>

{#snippet indent(depth: number)}<span style:width="{depth * 18}px"></span>{/snippet}

<div class="view">
  <ViewHeader {stage} title="Parameter Store">
    {#if list.value}<span class="muted">{t("parameters.count", { count: number(all.length) })}</span>{/if}
    {#snippet actions()}
      {#if list.updated}<span class="muted">{t("list.updated", { time: list.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={list.loading} onclick={() => list.refresh()} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if list.error}<Problem error={list.error} retry={() => list.refresh()} />{/if}
  {#if list.value?.valuesError}<Problem error={list.value.valuesError} title={t("parameters.values.failed")} retry={() => list.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if list.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.kinds?.length} onclick={() => filter.change({ kinds: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each kinds as { kind, count } (kind)}
          <Pill pressed={!!filter.value.kinds?.includes(kind)} onclick={() => toggle(kind)}>{t(`parameters.kind.${kind as "secret"}`)} {number(count)}</Pill>
        {/each}
        <span class="line"></span>
        <Pill pressed={!filter.value.flat} onclick={() => filter.change({ flat: false })}>{t("parameters.folders")}</Pill>
        <Pill pressed={filter.value.flat} onclick={() => filter.change({ flat: true })}>{t("parameters.flat")}</Pill>
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("parameters.search")}
          aria-label={t("parameters.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`parameters|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="type wide">{t("parameter.type")}</th>
              <th class="value">{t("parameter.value")}</th>
              <th class="number">{t("parameter.version")}</th>
              <th class="changed wide">{t("parameter.changed")}</th>
              <th class="by wide">{t("parameter.changedBy")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible as row ("folder" in row ? `folder|${row.folder}` : row.parameter.name)}
              {#if "folder" in row}
                <tr onclick={() => toggleFolder(row.folder)}>
                  <td title={row.folder}>
                    <button type="button" aria-expanded={row.open}>
                      {@render indent(row.depth)}<Icon name={row.open ? "down" : "right"} size={11} /><Icon name="folder" size={13} /><span class="label">{row.label}</span>
                    </button>
                    <span class="muted count">{number(row.count)}</span>
                  </td>
                  <td class="wide"></td>
                  <td>
                    {#if others.length}
                      <span class={["compare", { deep: row.depth > 0 }]}>
                        <span class="muted">{t("parameters.compare")}</span>
                        {#each others as other (other.id)}
                          <button
                            type="button"
                            class="link"
                            aria-label={t("parameters.compare.folder", { folder: row.folder, stage: other.name })}
                            onclick={(e) => {
                              e.stopPropagation();
                              pane.navigation.go({ stageId: stage.id, view: "parameterComparison", folder: row.folder, other: other.id });
                            }}>{other.name}</button
                          >
                        {/each}
                      </span>
                    {/if}
                  </td>
                  <td></td>
                  <td class="wide"></td>
                  <td class="wide"></td>
                </tr>
              {:else}
                {const p = $derived(row.parameter)}
                <tr class={{ selected: p.name === beside.marked }} onclick={() => beside.choose(p)} oncontextmenu={(e) => offerPlaces(e, routeOf(p))} {@attach p.name === beside.marked && follow}>
                  <td title={p.name}>
                    <button type="button" aria-pressed={p.name === beside.marked}>
                      {@render indent(row.depth)}<Icon name={p.secret ? "lock" : "parameter"} size={13} /><span class="label">{row.label}</span>
                    </button>
                  </td>
                  <td class="wide muted">{p.type}</td>
                  <td title={p.value ?? ""}>
                    {#if p.secret}<span class="muted">{t("parameter.hidden")}</span>{:else if p.value === null}<span class="muted" title={list.value.valuesError}>{t("service.unreadable")}</span>{:else}<code>{p.value}</code>{/if}
                  </td>
                  <td class="number">{number(p.number)}</td>
                  <td class="wide">{p.changed ? dateTime(new Date(p.changed), language) : "–"}</td>
                  <td class="wide muted" title={p.changedBy}>{roleOf(p.changedBy) || "–"}</td>
                </tr>
              {/if}
            {/each}
          </tbody>
        </table>
        {#if rows.length > limit}
          <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
        {:else if !rows.length}
          <p>{t(all.length ? "list.noMatch" : "parameters.none")}</p>
        {/if}
      </div>
    </div>
  {:else if !list.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .line {
    width: 1px;
    height: 18px;
    background: var(--line);
  }
  .type {
    width: 104px;
  }
  .value {
    width: 25%;
  }
  .number {
    width: 62px;
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .changed {
    width: 142px;
  }
  .by {
    width: 14%;
  }
  .count {
    margin-left: 6px;
  }
  td button {
    max-width: 100%;
    vertical-align: middle;
  }
  td button[aria-expanded] {
    max-width: calc(100% - 46px); /* leaves room for the count */
  }
  td button > :global(*) {
    flex: none;
  }
  td button .label {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  code {
    font-size: 12px;
  }
  .compare {
    display: inline-flex;
    gap: 7px;
  }
  /* Folders in others offer it only where the user is, or there would be too many. */
  .deep {
    opacity: 0;
  }
  tr:hover .deep,
  tr:focus-within .deep {
    opacity: 1;
  }
  .link {
    color: var(--accent);
    font-weight: 500;
  }
  tr.selected {
    background: var(--selected);
  }
  /* Next to a parameter, there is only room for the most important columns. */
  @container (width < 900px) {
    .wide {
      display: none;
    }
    .value {
      width: 36%;
    }
  }
</style>
