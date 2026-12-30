<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind, Service, type Secret } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import Pill from "../lib/Pill.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import { stages } from "../lib/stages.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { changes } from "./changes.svelte";
  import { filterOf } from "./filter";
  import { isOfKind, isOverdue, isUnused, matches } from "./secrets";
  import { accessedText, intervalText } from "./texts";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const secrets = new Polled(
    () => Service.Secrets(stage.id),
    () => changes.listPause(), // the list of AWS is up to five minutes old itself
  );
  untrack(() => {
    filter.load();
    secrets.refresh();
  });
  onDestroy(() => {
    secrets.stop();
    beside.stop();
  });

  // Another view has changed one of them.
  let seen = changes.count;
  $effect(() => {
    if (changes.count === seen) return;
    seen = changes.count;
    untrack(() => secrets.refresh());
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(secrets.value ?? []);
  const visible = $derived(filter.value ? all.filter((s) => matches(s, filter.value!, stages.now)) : []);
  const kinds = $derived(
    [Kind.KindOverdue, Kind.KindUnrotated, Kind.KindUnused, Kind.KindDeleted]
      .map((kind) => ({ kind, count: all.filter((s) => isOfKind(s, kind, stages.now)).length }))
      .filter(({ kind, count }) => count || filter.value?.kinds?.includes(kind)),
  );

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "secret" ? route.secret : "";
  });
  const routeOf = ({ arn }: Secret): Route => ({ stageId: stage.id, view: "secret", secret: arn });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (s) => s.arn, routeOf);

  function toggle(kind: Kind) {
    const old = filter.value!.kinds ?? [];
    filter.change({ kinds: old.includes(kind) ? old.filter((other) => other !== kind) : [...old, kind] });
  }
</script>

<div class="view">
  <ViewHeader {stage} title="Secrets Manager">
    {#if secrets.value}<span class="muted">{t("secrets.count", { count: number(all.length) })}</span>{/if}
    {#snippet actions()}
      {#if secrets.updated}<span class="muted" title={t("secrets.delay")}>{t("list.updated", { time: secrets.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={secrets.loading} onclick={() => secrets.refresh()} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if secrets.error}<Problem error={secrets.error} retry={() => secrets.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if secrets.updated && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.kinds?.length} onclick={() => filter.change({ kinds: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each kinds as { kind, count } (kind)}
          <Pill pressed={!!filter.value.kinds?.includes(kind)} onclick={() => toggle(kind)}>{t(`secrets.kind.${kind as "overdue"}`)} {number(count)}</Pill>
        {/each}
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("secrets.search")}
          aria-label={t("secrets.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`secrets|${stage.id}`, beside.step)}>
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              <th class="rotation">{t("secret.rotation")}</th>
              <th class="date wide">{t("secret.next")}</th>
              <th class="date wide">{t("parameter.changed")}</th>
              <th class="accessed">{t("secret.accessed")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible.slice(0, limit) as s (s.arn)}
              <tr class={{ selected: s.arn === beside.marked }} onclick={() => beside.choose(s)} oncontextmenu={(e) => offerPlaces(e, routeOf(s), !s.deleted)} {@attach s.arn === beside.marked && follow}>
                <td title={s.name}><button type="button" aria-pressed={s.arn === beside.marked}><Icon name="secret" size={13} /><span>{s.name}</span></button></td>
                <td>
                  {#if s.deleted}
                    <strong class="bad"><Icon name="cross" size={12} />{t("secret.deleted")}</strong>
                  {:else if isOverdue(s, stages.now)}
                    <strong class="late" title={t("secret.overdue.note")}><Icon name="warning" size={12} />{t("secret.overdue")}</strong>
                  {:else}
                    <span class={{ muted: !s.rotation.enabled }} title={s.rotation.schedule}>{intervalText(s.rotation)}</span>
                  {/if}
                </td>
                <td class="wide">{s.rotation.enabled && s.rotation.next && !s.deleted ? dateTime(new Date(s.rotation.next), language) : "–"}</td>
                <td class="wide">{s.changed ? dateTime(new Date(s.changed), language) : "–"}</td>
                <td>
                  {#if isUnused(s, stages.now)}
                    <strong class="late" title={t("secret.unused.note")}><Icon name="clock" size={12} />{accessedText(s.accessed)}</strong>
                  {:else}
                    {accessedText(s.accessed)}
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}
          <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "secrets.none")}</p>
        {/if}
      </div>
    </div>
  {:else if !secrets.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .rotation {
    width: 17%;
  }
  .date {
    width: 152px;
  }
  .accessed {
    width: 18%;
  }
  td button {
    max-width: 100%;
    vertical-align: middle;
  }
  td button span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .late,
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--warn);
    vertical-align: middle;
  }
  .bad {
    color: var(--bad);
  }
  tr.selected {
    background: var(--selected);
  }
  /* Next to a secret, there is only room for the most important columns. */
  @container (width < 900px) {
    .wide {
      display: none;
    }
    .rotation,
    .accessed {
      width: 27%;
    }
  }
</style>
