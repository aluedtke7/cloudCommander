<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { compare } from "../stepfunctions/compare";
  import { readJson } from "../stepfunctions/json";
  import JsonRows from "../stepfunctions/JsonRows.svelte";

  /** Shows a revision of a task definition as JSON, the way AWS describes it. */
  let {
    stage,
    revision,
    offered,
    onchoose,
  }: {
    stage: Stage;
    /** Given as family:revision. */
    revision: string;
    /** The revisions the user can choose from. */
    offered: string[];
    onchoose: (revision: string) => void;
  } = $props();

  const id = $props.id();
  const json = new Loader<string>();
  onDestroy(() => json.cancel());
  const load = () => json.load(Service.DefinitionJSON(stage.id, revision));
  $effect(() => {
    void revision;
    untrack(load);
  });

  const rows = $derived(json.value === undefined ? undefined : compare(readJson(json.value)).rows);
  let search = $state("");
  let view = $state<JsonRows>();

  /** The revision that was copied last. */
  let copied = $state("");
  async function copy() {
    const name = revision;
    await Clipboard.SetText(rows!.map((r) => r.left!.text).join("\n"));
    copied = name;
  }
</script>

{#if json.error}<Problem error={json.error} retry={load} />{/if}
<div class="panel">
  <div class="bar">
    <label for="{id}-revision">Revision</label>
    <select id="{id}-revision" class="control" value={revision} onchange={(e) => onchoose(e.currentTarget.value)}>
      {#each offered as name (name)}<option value={name}>{name}</option>{/each}
    </select>
    <Button disabled={!rows} onclick={copy}>{t(copied === revision ? "data.copied" : "data.copy")}</Button>
    <input class="control search" type="search" autocorrect="off" spellcheck="false" placeholder={t("data.search")} aria-label={t("data.search")} bind:value={search} onkeydown={(e) => e.key === "Enter" && view?.next()} />
  </div>
  <div class="scroll">
    {#if rows}
      {#key revision}<JsonRows bind:this={view} {rows} {search} />{/key}
    {:else if !json.error}
      <p role="status">{t("list.loading")}</p>
    {/if}
  </div>
</div>

<style>
  select {
    min-width: 0;
    max-width: 60%;
  }
</style>
