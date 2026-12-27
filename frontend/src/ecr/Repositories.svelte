<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, Trait, type Repository } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { bytes, dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import Pill from "../lib/Pill.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { RowDetails } from "../lib/rowDetails.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import { signedInStages } from "../lib/stages.svelte";
  import StageTag from "../lib/StageTag.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { VisibleRows } from "../lib/visibleRows";
  import { usePane } from "../lib/workspace.svelte";
  import { filterOf } from "./filter";
  import { hasTrait, matches, tagsOf, type Places, type RepositoryDetails } from "./images";
  import PlacementCell from "./PlacementCell.svelte";
  import ScanLabel from "./ScanLabel.svelte";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** With more, the app only reads all of them if a filter needs that. */
  const few = 100;
  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  /** Go remembers what it has read. When the view is only drawn anew, some minutes are no problem. */
  let since = new Date(Date.now() - 300_000);
  const details = new RowDetails<Repository, RepositoryDetails>(
    (r) => r.arn,
    (r) => Service.Overview(stage.id, r, since.toISOString()),
    (error) => ({ newest: null, count: 0, size: 0, scan: null, scanError: "", error }),
  );
  const users = $derived(signedInStages());
  const places = new RowDetails<Repository, Places>(
    (r) => r.arn,
    (r) => Service.Placements(stage.id, r, users.map((s) => s.id), since.toISOString()).then((placements) => ({ placements: placements ?? [] })),
    (error) => ({ placements: [], error }),
  );
  const parts = [details, places];
  const rows = new VisibleRows<Repository>({
    show: (r) => parts.forEach((part) => part.show(r)),
    hide: (r) => parts.forEach((part) => part.hide(r)),
  });
  const repositories = new Polled(
    () => {
      if (repositories.updated) {
        since = new Date();
        parts.forEach((part) => part.refresh());
      }
      return Service.Repositories(stage.id);
    },
    () => 300_000,
  );
  untrack(() => {
    filter.load();
    repositories.refresh();
  });
  onDestroy(() => {
    repositories.stop();
    parts.forEach((part) => part.stop());
    rows.stop();
    beside.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(repositories.value ?? []);
  const filtered = $derived(!!filter.value && (!!filter.value.traits?.length || !!filter.value.search.trim()));
  $effect(() => {
    const required = filtered || all.length <= few ? all : [];
    untrack(() => parts.forEach((part) => part.require(required)));
  });
  const userIds = $derived(users.map((s) => s.id).join());
  let shownUsers = untrack(() => userIds);
  $effect(() => {
    if (userIds === shownUsers) return;
    shownUsers = userIds;
    untrack(() => places.refresh());
  });
  const unread = $derived(all.filter((r) => !details.of(r) || !places.of(r)).length);
  const visible = $derived(filter.value ? all.filter((r) => matches(r, filter.value!, details.of(r), places.of(r))) : []);
  const traits = $derived(
    [Trait.TraitBehind, Trait.TraitVulnerable, Trait.TraitUnused].map((trait) => ({
      trait,
      count: all.filter((r) => hasTrait(trait, details.of(r), places.of(r))).length,
    })),
  );
  function toggle(trait: Trait) {
    const old = filter.value!.traits ?? [];
    filter.change({ traits: old.includes(trait) ? old.filter((other) => other !== trait) : [...old, trait] });
  }

  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "repository" ? route.repository : "";
  });
  const routeOf = (r: Repository): Route => ({ stageId: stage.id, view: "repository", repository: r.arn });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (r) => r.arn, routeOf);
</script>

<div class="view">
  <ViewHeader {stage} title="ECR">
    {#if repositories.value}<span class="muted">{t("repositories.count", { count: number(all.length) })}</span>{/if}
    {#snippet actions()}
      {#if repositories.updated}<span class="muted">{t("list.updated", { time: repositories.updated.toLocaleTimeString(language) })}</span>{/if}
      <Button disabled={repositories.loading} onclick={() => repositories.refresh()} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if repositories.error}<Problem error={repositories.error} retry={() => repositories.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if repositories.value && filter.value}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!filter.value.traits?.length} onclick={() => filter.change({ traits: [] })}>{t("flow.filter.all")} {number(all.length)}</Pill>
        {#each traits as { trait, count } (trait)}
          <Pill pressed={!!filter.value.traits?.includes(trait)} onclick={() => toggle(trait)}>
            {t(`repositories.trait.${trait as "behind"}`)}
            {unread ? "" : number(count)}
          </Pill>
        {/each}
        <input
          class="control search"
          type="search"
          autocorrect="off"
          spellcheck="false"
          placeholder={t("repositories.search")}
          aria-label={t("repositories.search")}
          value={filter.value.search}
          oninput={(e) => filter.change({ search: e.currentTarget.value })}
        />
      </div>
      <div class="scroll" {@attach rowKeys(`repositories|${stage.id}`, beside.step)}>
        <table style:--stages={users.length}>
          <thead>
            <tr>
              <th class="name">Repository</th>
              <th class="tag wide">{t("repositories.newest")}</th>
              <th class="pushed wide">{t("images.pushed")}</th>
              {#each users as user (user.id)}
                <th class="place"><span>{t("placement.in")} <StageTag stage={user} brief /></span></th>
              {/each}
              <th class="scan" title={t("repositories.scan.note")}>{t("images.scan")}</th>
              <th class="number count wide">Images</th>
              <th class="number size wide" title={t("repositories.size.note")}>{t("images.size")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible.slice(0, limit) as r (r.arn)}
              {const overview = $derived(details.of(r))}
              {const newest = $derived(overview?.newest)}
              <tr
                class={{ selected: r.arn === beside.marked }}
                onclick={() => beside.choose(r)}
                oncontextmenu={(e) => offerPlaces(e, routeOf(r))}
                {@attach rows.watch(r)}
                {@attach r.arn === beside.marked && follow}
              >
                <td title={r.name}><button type="button" aria-pressed={r.arn === beside.marked}><Icon name="layers" size={13} /><span>{r.name}</span></button></td>
                {#if overview?.error}
                  <td class="muted wide" title={overview.error}>{t("service.unreadable")}</td>
                  <td class="wide"></td>
                {:else}
                  <td class="wide" title={newest ? tagsOf(newest) : undefined}>
                    {#if !overview}<span class="muted">…</span>{:else if newest}{tagsOf(newest) || t("images.untagged")}{:else}<span class="muted">{t("repositories.empty")}</span>{/if}
                  </td>
                  <td class="wide">{newest?.pushed ? dateTime(new Date(newest.pushed), language) : ""}</td>
                {/if}
                {#each users as user (user.id)}
                  <td><PlacementCell placement={places.of(r)?.placements.find((p) => p.stageId === user.id)} error={places.of(r)?.error} /></td>
                {/each}
                {#if overview?.error}
                  <td class="muted" title={overview.error}>{t("service.unreadable")}</td>
                  <td class="wide"></td>
                  <td class="wide"></td>
                {:else}
                  <td>{#if !overview || newest}<ScanLabel scan={overview?.scan} error={overview?.scanError} />{/if}</td>
                  <td class="number wide">{overview ? number(overview.count) : "…"}</td>
                  <td class="number wide">{overview ? bytes(overview.size, language) : "…"}</td>
                {/if}
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}<p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>{/if}
        {#if filtered && unread}
          <p role="status">{t("repositories.reading", { count: number(unread) })}</p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "repositories.none")}</p>
        {/if}
        {#if all.length}<p class="note">{t("placement.note")}</p>{/if}
      </div>
    </div>
  {:else if !repositories.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  /* With many stages, the table scrolls to the side. */
  table {
    min-width: calc(640px + var(--stages) * 150px);
  }
  .name {
    width: 20%;
  }
  .place {
    width: 150px;
  }
  .place span {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .note {
    font-size: 11px;
  }
  .pushed {
    width: 116px;
  }
  .scan {
    width: 190px;
  }
  .count {
    width: 70px;
  }
  .size {
    width: 88px;
  }
  .number {
    padding-right: 10px;
    text-align: right;
  }
  td button {
    max-width: 100%;
  }
  td button span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  tr.selected {
    background: var(--selected);
  }
  /* Next to a repository, there is only room for the most important columns. */
  @container (width < 760px) {
    .wide {
      display: none;
    }
    table {
      min-width: calc(300px + var(--stages) * 140px);
    }
    .name {
      width: auto;
    }
    .place {
      width: 140px;
    }
    .scan {
      width: 150px;
    }
  }
</style>
