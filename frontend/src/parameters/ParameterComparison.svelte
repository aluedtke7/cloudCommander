<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Windows } from "../../bindings/github.com/aluedtke7/cloudCommander";
  import { Service, type Parameter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import Pill from "../lib/Pill.svelte";
  import { Polled } from "../lib/polled.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { stages } from "../lib/stages.svelte";
  import StageTag from "../lib/StageTag.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { changes } from "./changes.svelte";
  import { compareFolders, type Pair, type Result } from "./comparison";

  /** Compares a folder of a stage with another stage, whose ID is given. */
  let { stage, folder, other: otherId }: { stage: Stage; folder: string; other: string } = $props();

  const { navigation } = usePane();
  const other = $derived(stages.views.find((v) => v.stage.id === otherId)?.stage);

  // The parent creates a new view for every folder and stage.
  // svelte-ignore state_referenced_locally
  const lists = [stage.id, otherId].map((id) => new Polled(() => Service.Parameters(id), () => changes.listPause()));
  const secrets = new Loader<Record<string, boolean | undefined> | null>();
  const refresh = () => lists.forEach((list) => list.refresh());
  untrack(() => other && refresh());
  onDestroy(() => {
    lists.forEach((list) => list.stop());
    secrets.cancel();
  });

  // Another view has changed one of them.
  let seen = changes.count;
  $effect(() => {
    if (changes.count === seen) return;
    seen = changes.count;
    untrack(() => other && refresh());
  });

  const comparison = $derived.by(() => {
    const [mine, theirs] = lists.map((list) => list.value);
    if (!mine || !theirs || !other) return undefined;
    return compareFolders(folder, { stage, parameters: mine.parameters ?? [] }, { stage: other, parameters: theirs.parameters ?? [] });
  });
  /** What came out for secret values, by the keys of their pairs, which contain the versions. */
  let compared = $state.raw<Record<string, Result>>({});
  const pairs = $derived((comparison?.pairs ?? []).map((pair) => ({ ...pair, result: compared[pair.key] ?? pair.result })));
  const waiting = $derived(pairs.filter((pair) => pair.result === "secret"));

  /** The stages have the same order as everywhere. */
  const order = $derived(stages.views.findIndex((v) => v.stage.id === stage.id) <= stages.views.findIndex((v) => v.stage.id === otherId) ? [0, 1] : [1, 0]);
  const sides = $derived(other ? order.map((i) => ({ i, stage: [stage, other][i], folder: comparison?.folders[i] ?? folder, list: lists[i] })) : []);

  const results: Result[] = ["different", "missing", "same", "secret", "unreadable"];
  let only = $state<Result>();
  let search = $state("");
  const countOf = (result: Result) => pairs.filter((pair) => pair.result === result).length;
  const visible = $derived.by(() => {
    const query = search.trim().toLowerCase();
    return pairs.filter((pair) => (!only || pair.result === only) && [pair.label, ...pair.sides.map((p) => p?.value ?? "")].some((text) => text.toLowerCase().includes(query)));
  });
  const nameOfResult = (result: Result) => (result === "unreadable" ? t("service.unreadable") : t(`comparison.${result}`));

  async function compareSecrets() {
    const asked = waiting;
    const request = Service.SameSecrets(stage.id, otherId, asked.map(({ sides: [mine, theirs] }) => ({ name: mine!.name, other: theirs!.name })));
    await secrets.load(request);
    if (!secrets.isCurrent(request) || !secrets.value) return;
    const found: Record<string, Result> = {};
    for (const { key, sides: [mine] } of asked) {
      const same = secrets.value[mine!.name];
      if (same !== undefined) found[key] = same ? "same" : "different";
    }
    compared = { ...compared, ...found };
  }

  /** Then the type is what differs, even if the values look the same. */
  const hasOtherType = ({ sides: [mine, theirs] }: Pair) => !!mine && !!theirs && mine.type !== theirs.type;
  const missingIn = ({ sides: [mine] }: Pair) => (mine ? other! : stage).name;
</script>

{#snippet value(p: Parameter | undefined, i: number, same: boolean, typed: boolean)}
  {#if !p}
    <span class="muted">–</span>
  {:else}
    <button type="button" class={{ muted: same || p.secret || p.value === null }} onclick={() => navigation.go({ stageId: [stage.id, otherId][i], view: "parameter", parameter: p.name })}>
      {#if p.secret}<Icon name="lock" size={12} /><span>{t("parameter.hidden")}</span>{:else if p.value === null}<span>{t("service.unreadable")}</span>{:else}<code>{p.value || '""'}</code>{/if}
      {#if typed}<small class="muted">{p.type}</small>{/if}
    </button>
  {/if}
{/snippet}

<div class="view">
  <header>
    {#each sides as side, i (side.i)}
      {#if i}<span class="muted"><Icon name="swap" size={14} /></span>{/if}
      <div><StageTag stage={side.stage} brief /><h1>{side.folder}</h1></div>
    {/each}
    {#if comparison}<span class="muted">{t("parameters.count", { count: number(pairs.length) })}</span>{/if}
    <span class="space"></span>
    {#if other}
      <Button onclick={() => Windows.OpenSettings(stage.id)}>{t("comparison.mapping")}</Button>
      {#if waiting.length}<Button disabled={secrets.loading} title={t("comparison.secrets.note")} onclick={compareSecrets}><Icon name="eye" />{t("comparison.secrets")}</Button>{/if}
      <Button disabled={lists.some((list) => list.loading)} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/if}
  </header>
  {#each sides as { i, stage: { name }, list } (i)}
    {#if list.error}<Problem error={list.error} title={t("comparison.failed", { stage: name })} retry={() => list.refresh()} />{/if}
    {#if list.value?.valuesError}<Problem error={list.value.valuesError} title="{name}: {t('parameters.values.failed')}" retry={() => list.refresh()} />{/if}
  {/each}
  {#if secrets.error}<Problem error={secrets.error} title={t("comparison.secrets.failed")} retry={compareSecrets} />{/if}
  {#if !other}
    <p class="muted">{t("comparison.gone")}</p>
  {:else if comparison}
    <div class="panel">
      <div class="bar">
        <Pill pressed={!only} onclick={() => (only = undefined)}>{t("flow.filter.all")} {number(pairs.length)}</Pill>
        {#each results as result (result)}
          {const count = $derived(countOf(result))}
          {#if count || only === result}<Pill pressed={only === result} onclick={() => (only = result)}>{nameOfResult(result)} {number(count)}</Pill>{/if}
        {/each}
        <input class="control search" type="search" autocorrect="off" spellcheck="false" placeholder={t("parameters.search")} aria-label={t("parameters.search")} bind:value={search} />
      </div>
      <div class="scroll">
        <table>
          <thead>
            <tr>
              <th>{t("clusters.name")}</th>
              {#each sides as { i, stage: { name } } (i)}<th class="value">{name}</th>{/each}
              <th class="result">{t("comparison.result")}</th>
            </tr>
          </thead>
          <tbody>
            {#each visible as pair (pair.key)}
              <tr>
                <td title={pair.sides.map((p) => p?.name).filter(Boolean).join("\n")}><strong>{pair.label}</strong></td>
                {#each order as i (i)}<td title={pair.sides[i]?.value ?? ""}>{@render value(pair.sides[i], i, pair.result === "same", hasOtherType(pair))}</td>{/each}
                <td>
                  {#if pair.result === "different"}
                    <strong class="late"><Icon name="warning" size={12} />{t("comparison.different")}</strong>
                  {:else if pair.result === "missing"}
                    <strong class="bad"><Icon name="cross" size={12} />{t("comparison.missingIn", { stage: missingIn(pair) })}</strong>
                  {:else}
                    <span class="muted">{nameOfResult(pair.result)}</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if !visible.length}<p>{t(pairs.length ? "list.noMatch" : "comparison.none")}</p>{/if}
      </div>
    </div>
  {:else if !lists.some((list) => list.error)}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  header,
  header div {
    min-width: 0;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
  }
  header {
    flex: none;
  }
  h1 {
    min-width: 0;
    font-size: var(--title-size);
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .space {
    flex: 1;
  }
  .value {
    width: 28%;
  }
  .result {
    width: 160px;
  }
  td button {
    max-width: 100%;
    font-weight: 400;
    vertical-align: middle;
  }
  td button > :global(*) {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  code {
    font-size: 12px;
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
</style>
