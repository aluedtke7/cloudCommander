<script lang="ts">
  import type { Step } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import TaskBadge from "../lib/TaskBadge.svelte";
  import { curve, type Box, type Layout } from "./flow";
  import Self from "./FlowGraph.svelte";
  import { total } from "./tasks";

  let {
    layout,
    steps,
    selected,
    onselect,
    onopen,
  }: {
    layout: Layout;
    steps: Map<string, Step>;
    selected: string;
    onselect: (step: string) => void;
    /** Opens a group of steps. */
    onopen: (id: string) => void;
  } = $props();

  const tasks = (b: Box) => b.states.reduce((n, s) => n + total(steps.get(s.name)!.counts), 0);
  const subs = (b: Box) => b.states.reduce((n, s) => n + total(steps.get(s.name)!.executionCounts), 0);
  const starts = (b: Box) => b.states.some((s) => s.service === "ecs");
</script>

<div class="flow" style:width="{layout.width}px" style:height="{layout.height}px">
  <svg aria-hidden="true" width={layout.width} height={layout.height}>
    {#each layout.lines as line (`${line.from}|${line.to}`)}<path class={{ caught: line.caught, taken: line.taken }} d={curve(line.points)} />{/each}
  </svg>
  {#each layout.boxes as b (b.id)}
    {const state = $derived(b.states[0])}
    {const step = $derived(steps.get(state.name)!)}
    {const count = $derived(tasks(b))}
    <div
      class={["box", step.status, { group: b.states.length > 1, container: b.inner.length, selected: state.name === selected }]}
      style:left="{b.x}px"
      style:top="{b.y}px"
      style:width="{b.width}px"
      style:height="{b.height}px"
    >
      {#if b.states.length > 1}
        <button type="button" title={b.states.map((s) => s.name).join("\n")} onclick={() => onopen(b.id)}>
          <span class="text">
            <strong>{t("flow.steps", { count: String(b.states.length) })}</strong>
            <StatusLabel status={step.status} text={t(step.status === "waiting" ? "status.waiting" : "flow.allSucceeded")} />
          </span>
          {#if count}<TaskBadge {count} />{/if}
          {#if subs(b)}<TaskBadge kind="executions" count={subs(b)} />{/if}
          <Icon name="down" size={12} />
        </button>
      {:else}
        <button
          type="button"
          class={{ header: b.inner.length }}
          aria-pressed={state.name === selected}
          title={state.name}
          onclick={() => onselect(state.name)}
        >
          <span class="text">
            <strong>{state.name}</strong>
            <span class="line">
              <StatusLabel status={step.status} />
              {#if step.mapRun}
                <small>
                  {t("flow.mapRun", {
                    started: number(step.mapRun.total - step.mapRun.pending),
                    total: number(step.mapRun.total),
                  })}
                </small>
              {/if}
            </span>
          </span>
          {#if count}
            <TaskBadge {count} />
          {:else if subs(b)}
            <TaskBadge kind="executions" count={subs(b)} />
          {:else}
            <small>
              {starts(b)
                ? "ECS"
                : state.distributed && !step.mapRun
                  ? "Distributed Map"
                  : state.service || t(`type.${state.type}` as Key)}
            </small>
          {/if}
        </button>
        {#each b.inner as inner, i (i)}
          <div class="inner" style:left="{inner.x}px" style:top="{inner.y}px">
            <Self layout={inner.layout} {steps} {selected} {onselect} {onopen} />
          </div>
        {/each}
      {/if}
    </div>
  {/each}
</div>

<style>
  .flow {
    position: relative;
  }
  svg {
    position: absolute;
  }
  path {
    fill: none;
    stroke: var(--line);
    stroke-width: 1.5;
  }
  path.taken {
    stroke: var(--ok);
    stroke-width: 3.5;
  }
  path.caught {
    stroke: var(--bad);
    stroke-dasharray: 5 4;
  }
  .box,
  .inner {
    position: absolute;
  }
  .box {
    box-sizing: border-box;
    border: 2.5px solid var(--ok);
    border-radius: var(--radius);
    background: var(--bg);
  }
  .box.waiting {
    border: 1px solid var(--line);
  }
  .box.waiting strong {
    color: var(--muted);
  }
  .box.failed {
    border-color: var(--bad);
    background: var(--bad-bg);
  }
  .box.running {
    border-color: var(--accent);
  }
  .box.aborted {
    border-color: var(--muted);
  }
  .box.group,
  .box.container {
    background: var(--panel);
  }
  .box.selected {
    background: var(--selected);
  }
  button {
    width: 100%;
    height: 100%;
    padding: 0 10px;
    display: flex;
    align-items: center;
    gap: 8px;
    border: 0;
    border-radius: inherit;
    background: transparent;
    text-align: left;
  }
  button.header {
    height: 50px;
  }
  .line {
    display: flex;
    gap: 6px;
  }
  .text {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    font-size: 11px;
  }
  strong {
    overflow: hidden;
    font-size: 12px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  small {
    flex: none;
    font-size: 11px;
    color: var(--muted);
  }
</style>
