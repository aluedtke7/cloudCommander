<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Data, type Detail } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { Loader } from "../lib/loader.svelte";
  import Pill from "../lib/Pill.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { sideBySide } from "./compare";
  import DataHeader from "./DataHeader.svelte";
  import DifferenceList from "./DifferenceList.svelte";
  import ExecutionPicker, { type Chosen } from "./ExecutionPicker.svelte";
  import { inline, readJson, type Json } from "./json";
  import JsonRows from "./JsonRows.svelte";
  import { runsInMapRun, type Listed } from "./tasks";

  /** Shows what went into a step and what came out, also compared with another execution. */
  let {
    stage,
    detail,
    states,
    initial,
  }: {
    stage: Stage;
    detail: Detail;
    states: Listed[];
    /** The step to begin with. "" stands for the whole execution. */
    initial: string;
  } = $props();

  const id = $props.id();
  type Part = "input" | "output" | "error";
  /** Lets Go choose the run, preferably one that failed. */
  const anyRun = -1;
  /** Stands for no step in the selection. No step can have this name, and an empty value would look like a hint. */
  const wholeExecution = "*";

  // svelte-ignore state_referenced_locally
  let step = $state(initial);
  let part = $state<Part>("input");
  let leftRun = $state(anyRun);
  let rightRun = $state(anyRun);
  let other = $state.raw<Chosen>();
  let choosing = $state(false);
  let onlyDifferences = $state(false);
  let search = $state("");
  let view = $state<JsonRows>();

  const left = new Loader<Data>();
  const right = new Loader<Data>();
  onDestroy(() => {
    left.cancel();
    right.cancel();
  });

  const comparing = $derived(!!other && !choosing);
  const [leftText, rightText] = $derived([textOf(left.value), textOf(comparing ? right.value : undefined)]);
  const comparison = $derived(sideBySide(parsed(leftText), parsed(rightText)));

  let shown = "";
  // A running execution brings a new detail with every refresh.
  $effect(() => {
    void [detail, step, leftRun];
    untrack(loadLeft);
  });
  $effect(() => {
    void [other, step, rightRun];
    untrack(loadRight);
  });

  function loadLeft() {
    const key = `${step}|${leftRun}`;
    left.load(Service.StepData(stage.id, detail.execution.arn, step, leftRun), key === shown);
    shown = key;
  }

  function loadRight() {
    if (other) right.load(Service.StepData(other.stage.id, other.execution.arn, step, rightRun));
  }

  /** The chosen part as JSON, or "" if there is none. */
  function textOf(data: Data | undefined): string {
    if (!data) return "";
    if (part !== "error") return data[part];
    return data.error || data.cause ? inline({ Error: data.error, Cause: readJson(data.cause) }) : "";
  }

  function parsed(text: string): Json | undefined {
    return text ? readJson(text) : undefined;
  }

  function missing(data: Data): string {
    if (data.runs) return t(`data.none.${part}`);
    return t(runsInMapRun(states, step) ? "data.notRun.map" : "data.notRun");
  }

  function chooseStep(name: string) {
    step = name === wholeExecution ? "" : name;
    leftRun = rightRun = anyRun;
  }

  function compareWith(chosen: Chosen) {
    other = chosen;
    rightRun = anyRun;
    choosing = false;
  }

  function stop() {
    other = undefined;
    right.cancel();
    onlyDifferences = false;
  }
</script>

{#snippet side(loader: Loader<Data>, text: string)}
  {#if loader.error}
    <Problem error={loader.error} retry={loader === left ? loadLeft : loadRight} />
  {:else if !loader.value}
    <p role="status">{t("list.loading")}</p>
  {:else if !text}
    <p>{missing(loader.value)}</p>
  {/if}
{/snippet}

<div class="panel">
  <div class="bar">
    <label for="{id}-step"><strong>{t("timeline.step")}</strong></label>
    <select id="{id}-step" class="control" value={step || wholeExecution} onchange={(e) => chooseStep(e.currentTarget.value)}>
      <option value={wholeExecution}>{t("data.execution")}</option>
      {#each states as { state, depth } (state.name)}
        <option value={state.name}>{"\u00a0\u00a0".repeat(depth)}{state.name}</option>
      {/each}
    </select>
    {#each ["input", "output", "error"] as const as p (p)}
      <Pill pressed={part === p} onclick={() => (part = p)}>{t(`data.${p}`)}</Pill>
    {/each}
    {#if comparing}
      <Pill pressed={onlyDifferences} onclick={() => (onlyDifferences = !onlyDifferences)}>{t("data.onlyDifferences")}</Pill>
    {/if}
    <input
      class="control search"
      type="search"
      placeholder={t("data.search")}
      aria-label={t("data.search")}
      bind:value={search}
      onkeydown={(e) => e.key === "Enter" && view?.next()}
    />
    {#if !choosing}
      <Button onclick={() => (choosing = true)}>{t(other ? "data.change" : "data.compare")}</Button>
      {#if other}<Button onclick={stop}>{t("data.stop")}</Button>{/if}
    {/if}
  </div>
  <div class={["content", { choosing }]}>
    <div class="data">
      <div class={["sources", { two: comparing }]}>
        <DataHeader
          source={{ stage, execution: detail.execution }}
          data={left.value}
          text={leftText}
          onrun={(run) => (leftRun = run)}
        />
        {#if other && comparing}
          <DataHeader source={other} data={right.value} text={rightText} onrun={(run) => (rightRun = run)} />
        {/if}
      </div>
      <div class="scroll">
        <div class={["states", { two: comparing }]}>
          <div>{@render side(left, leftText)}</div>
          {#if comparing}<div>{@render side(right, rightText)}</div>{/if}
        </div>
        {#key `${step}|${part}`}
          <JsonRows
            bind:this={view}
            rows={comparison.rows}
            sides={comparing ? ["left", "right"] : ["left"]}
            {search}
            onlyDifferences={onlyDifferences && !!leftText && !!rightText}
          />
        {/key}
      </div>
    </div>
    {#if choosing}
      <ExecutionPicker {stage} {detail} onchoose={compareWith} oncancel={() => (choosing = false)} />
    {:else if leftText && rightText}
      <DifferenceList
        differences={comparison.differences}
        whole={t(`data.${part}`)}
        onchoose={(d) => view?.show(comparison.rows[d.row])}
      />
    {/if}
  </div>
</div>

<style>
  .bar select {
    max-width: 240px;
  }
  .content {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .content.choosing {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .data {
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .choosing .data {
    border-right: 1px solid var(--line);
  }
  .sources {
    flex: none;
    border-bottom: 1px solid var(--line);
  }
  .sources.two,
  .states.two {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .two > :global(* + *) {
    border-left: 1px solid var(--line);
  }
  p {
    padding: 14px;
    color: var(--muted);
    text-align: center;
  }
</style>
