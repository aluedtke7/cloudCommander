<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Definition, type DefinitionUse } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import type { Route } from "../lib/navigation.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { RowDetails } from "../lib/rowDetails.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import { searchOf } from "../lib/searches.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { VisibleRows } from "../lib/visibleRows";
  import { usePane } from "../lib/workspace.svelte";
  import { usersOf } from "./definitions";
  import EcsLists from "./EcsLists.svelte";
  import { size } from "./tasks";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  /** More rows at once make the window slow. */
  const step = 500;
  let limit = $state(step);

  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const search = searchOf(stage.id, "taskDefinitions");
  const families = new Loader<string[] | null>();
  const uses = new Loader<DefinitionUse[] | null>();
  /** AWS lists only the names. The rest takes a request for each, so it is read for those the user can see. */
  const latest = new RowDetails<string, { definition?: Definition; error?: string }>(
    (family) => family,
    (family) => Service.Definition(stage.id, family).then((definition) => ({ definition })),
    (error) => ({ error }),
  );
  const rows = new VisibleRows<string>(latest);

  function load(fresh: boolean) {
    families.load(Service.Families(stage.id), true);
    uses.load(Service.DefinitionUses(stage.id, fresh), true);
  }
  function refresh() {
    load(true);
    latest.refresh();
  }
  untrack(() => load(false));
  onDestroy(() => {
    families.cancel();
    uses.cancel();
    rows.stop();
    latest.stop();
    beside.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(families.value ?? []);
  const visible = $derived(all.filter((family) => search.matches(family)));

  const routeOf = (family: string): Route => ({ stageId: stage.id, view: "taskDefinition", family });
  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "taskDefinition" ? route.family : "";
  });
  const beside = new BesideList(pane, () => shown, () => visible.slice(0, limit), (family) => family, routeOf);
</script>

<div class="view">
  <ViewHeader {stage} title="ECS">
    {#snippet actions()}
      <Button disabled={families.loading || uses.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if families.error}<Problem error={families.error} retry={refresh} />{/if}
  <div class="panel">
    <div class="bar">
      <EcsLists stageId={stage.id} shown="taskDefinitions" count={families.value ? visible.length : undefined} />
      <input class="control search" type="search" autocorrect="off" spellcheck="false" aria-label={t("definitions.search")} placeholder={t("definitions.search")} bind:value={search.text} />
    </div>
    <div class="scroll" {@attach rowKeys(`taskDefinitions|${stage.id}`, beside.step)}>
      <table>
        <thead>
          <tr>
            <th>{t("clusters.name")}</th>
            <th class="number">Revision</th>
            <th class="registered wide">{t("definitions.registered")}</th>
            <th class="size wide">{t("tasks.size")}</th>
            <th class="users" title={t("definitions.users.note")}>{t("definitions.users")}</th>
          </tr>
        </thead>
        <tbody>
          {#each visible.slice(0, limit) as family (family)}
            {const d = $derived(latest.of(family)?.definition)}
            {const error = $derived(latest.of(family)?.error)}
            {const users = $derived(usersOf(family, uses.value ?? []))}
            <tr class={{ selected: family === beside.marked }} onclick={() => beside.choose(family)} oncontextmenu={(e) => offerPlaces(e, routeOf(family))} {@attach family === beside.marked && follow} {@attach rows.watch(family)}>
              <td title={family}>
                <button type="button" aria-pressed={family === beside.marked}><Icon name="document" size={13} /><span>{family}</span></button>
              </td>
              <td class="number" title={error}>{#if d}{d.revision}{:else}<span class="muted">{error ? "–" : "…"}</span>{/if}</td>
              <td class="wide">{d?.registered ? dateTime(new Date(d.registered), language) : ""}</td>
              <td class="wide">{d ? size(d.cpu, d.memory, language) || "–" : ""}</td>
              <td title={users.map((u) => u.name).join("\n")}>
                {#if uses.error}
                  <span class="muted" title={uses.error}>{t("service.unreadable")}</span>
                {:else if !uses.value}
                  <span class="muted">…</span>
                {:else if users.length}
                  {users[0].service ? users[0].name : t("definitions.tasks")}{#if users.length > 1}&nbsp;<span class="muted">+{users.length - 1}</span>{/if}
                {:else}
                  <span class="muted" title={t("definitions.users.note")}>–</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
      {#if visible.length > limit}
        <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
      {:else if !families.value && !families.error}
        <p role="status">{t("list.loading")}</p>
      {:else if families.value && !visible.length}
        <p>{t(all.length ? "list.noMatch" : "definitions.none")}</p>
      {/if}
    </div>
  </div>
</div>

<style>
  .panel {
    container-type: inline-size;
  }
  tr.selected {
    background: var(--selected);
  }
  td button {
    max-width: 100%;
    vertical-align: middle;
  }
  td button span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .number {
    width: 74px;
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .registered {
    width: 140px;
  }
  .size {
    width: 130px;
  }
  .users {
    width: 26%;
  }
  /* Next to a task definition, there is only room for the most important columns. */
  @container (width < 760px) {
    .wide {
      display: none;
    }
  }
</style>
