<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Data, type Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { compare } from "./compare";
  import { readJson } from "./json";
  import JsonRows from "./JsonRows.svelte";

  /** The input or output of an ECS task: its beginning on one line, and all of it when opened. */
  let {
    stage,
    execution,
    step,
    task,
    part,
  }: { stage: Stage; execution: string; step: string; task: Task; part: "input" | "output" } = $props();

  let open = $state(false);
  const data = new Loader<Data>();
  onDestroy(() => data.cancel());

  const beginning = $derived(task[part]);
  const run = $derived(task.run);
  const rows = $derived(data.value ? compare(readJson(data.value[part])).rows : []);

  $effect(() => {
    void [beginning, run];
    if (open) untrack(load);
  });

  function load() {
    data.load(Service.StepData(stage.id, execution, step, run), true);
  }
</script>

{#if beginning}
  <button type="button" aria-expanded={open} onclick={() => (open = !open)}>
    <Icon name={open ? "down" : "right"} size={11} />
    <span>{t(`data.${part}`)}</span>
    {#if !open}<code>{beginning}</code>{/if}
  </button>
  {#if open}
    <div class="all">
      {#if data.error}
        <Problem error={data.error} retry={load} />
      {:else if data.value}
        <JsonRows {rows} />
      {:else}
        <p role="status">{t("list.loading")}</p>
      {/if}
    </div>
  {/if}
{:else}
  <small>{t(`data.none.${part}`)}</small>
{/if}

<style>
  button {
    min-width: 0;
    padding: 2px 0;
    display: flex;
    align-items: center;
    gap: 6px;
    border: 0;
    background: none;
    font-size: 11px;
    text-align: left;
  }
  button :global(svg) {
    flex: none;
  }
  code {
    min-width: 0;
    overflow: hidden;
    font-family: var(--mono);
    color: var(--muted);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .all {
    max-height: 260px;
    overflow: auto;
    border: 1px solid var(--line);
    border-radius: var(--radius);
  }
  p {
    padding: 8px;
  }
  small {
    padding-left: 17px;
    font-size: 11px;
    color: var(--muted);
  }
</style>
