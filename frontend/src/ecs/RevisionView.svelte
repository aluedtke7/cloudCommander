<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Revision } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import Pill from "../lib/Pill.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import type { Route } from "../lib/navigation.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import { compare } from "../stepfunctions/compare";
  import DifferenceList from "../stepfunctions/DifferenceList.svelte";
  import { readJson } from "../stepfunctions/json";
  import JsonRows from "../stepfunctions/JsonRows.svelte";
  import { revisionBefore, revisionsToOffer } from "./tasks";

  const navigation = useNavigation();
  /** Compares two revisions of a task definition, or shows the only one. */
  let {
    stage,
    title,
    deployed,
    current,
    back,
  }: {
    stage: Stage;
    title: string;
    /** The revisions that matter most, such as those a service has used, latest first. It begins with the first one. */
    deployed: string[];
    /** The revision that is in use, if it is about a service. */
    current?: string;
    /** Where the user has come from. */
    back: { label: string; route: Route };
  } = $props();

  const uid = $props.id();
  const listed = new Loader<string[] | null>();
  const left = new Loader<Revision>();
  const right = new Loader<Revision>();
  onDestroy(() => [listed, left, right].forEach((loader) => loader.cancel()));

  const offered = $derived(revisionsToOffer(deployed, listed.value ?? []));
  let chosen = $state<{ left?: string; right?: string }>({});
  // Begins with what the latest deployment has changed.
  const newer = $derived(chosen.right ?? deployed[0]);
  const older = $derived(chosen.left ?? revisionBefore(newer, deployed, offered));

  let onlyDifferences = $state(true);
  let search = $state("");
  let view = $state<JsonRows>();

  /** There may be more until AWS has listed them. */
  const single = $derived(!older && !listed.loading);
  const comparison = $derived.by(() => {
    if (!right.value || (!single && !left.value)) return undefined;
    const content = readJson(right.value.content);
    return compare(single ? content : readJson(left.value!.content), content);
  });

  const loadListed = () => listed.load(Service.Revisions(stage.id, deployed[0].split(":")[0]));
  untrack(loadListed);
  $effect(() => load(left, older));
  $effect(() => load(right, newer));

  function load(loader: Loader<Revision>, name: string | undefined) {
    const request = name && Service.Revision(stage.id, name);
    untrack(() => request && loader.load(request));
  }
</script>

{#snippet side(id: "left" | "right", name: string | undefined, loader: Loader<Revision>)}
  <div class="side">
    <label for="{uid}-{id}">{t(single ? "revision.shown" : id === "left" ? "revision.from" : "revision.to")}</label>
    <select id="{uid}-{id}" class="control" value={name} onchange={(e) => (chosen = { ...chosen, [id]: e.currentTarget.value })}>
      {#each offered as revision (revision)}
        <option value={revision}>{revision}{revision === current ? ` (${t("status.current")})` : ""}</option>
      {/each}
    </select>
    {#if loader.value?.registered}
      <span class="muted">
        {t("revision.registered", {
          time: dateTime(new Date(loader.value.registered), preferences.view.activeLanguage),
          by: loader.value.registeredBy || "–",
        })}
      </span>
    {/if}
  </div>
{/snippet}

<div class="view">
  <ViewHeader {stage} {title}>
    <span class="muted">{t(single ? "tasks.definition" : "revision.title")}</span>
    {#snippet actions()}
      <Button onclick={() => navigation.go(back.route)}>{back.label}</Button>
    {/snippet}
  </ViewHeader>
  {#if left.error}<Problem error={left.error} retry={() => load(left, older)} />{/if}
  {#if right.error}<Problem error={right.error} retry={() => load(right, newer)} />{/if}
  <div class="panel">
    <div class="bar">
      {#if single}
        <span class="muted">{t(listed.error ? "revision.unlisted" : "revision.single")}</span>
      {:else}
        <Button disabled={!older} onclick={() => (chosen = { left: newer, right: older })} aria-label={t("revision.swap")} title={t("revision.swap")}>
          <Icon name="swap" />
        </Button>
        <Pill pressed={onlyDifferences} onclick={() => (onlyDifferences = !onlyDifferences)}>{t("data.onlyDifferences")}</Pill>
      {/if}
      {#if listed.error && !single}<span class="muted" title={listed.error}>{t("revision.unlisted")}</span>{/if}
      <input
        class="control search"
        type="search"
        placeholder={t("revision.search")}
        aria-label={t("revision.search")}
        bind:value={search}
        onkeydown={(e) => e.key === "Enter" && view?.next()}
      />
    </div>
    {#if older || single}
      <div class="content">
        <div class="data">
          <div class={["sides", { single }]}>
            {#if older}{@render side("left", older, left)}{/if}
            {@render side("right", newer, right)}
          </div>
          <div class="scroll">
            {#if comparison}
              {#key `${older}|${newer}`}
                <JsonRows bind:this={view} rows={comparison.rows} sides={single ? ["right"] : ["left", "right"]} {search} onlyDifferences={onlyDifferences && !single} />
              {/key}
            {:else if !left.error && !right.error}
              <p role="status">{t("list.loading")}</p>
            {/if}
          </div>
        </div>
        {#if comparison && !single}
          <DifferenceList
            differences={comparison.differences}
            whole={t("tasks.definition")}
            onchoose={(d) => view?.show(comparison.rows[d.row])}
          />
        {/if}
      </div>
    {:else}
      <p class="muted" role="status">{t("list.loading")}</p>
    {/if}
  </div>
</div>

<style>
  .content {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  .data {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .sides {
    flex: none;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    border-bottom: 1px solid var(--line);
  }
  .sides.single {
    grid-template-columns: minmax(0, 1fr);
  }
  .side {
    min-width: 0;
    padding: 7px 12px;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 9px;
  }
  .side + .side {
    border-left: 1px solid var(--line);
  }
  select {
    min-width: 0;
    max-width: 100%;
  }
  p {
    padding: 14px;
    text-align: center;
  }
</style>
