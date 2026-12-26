<script lang="ts">
  import type { TaskSummary } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import Icon, { type IconName } from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import { describe } from "./describe";
  import { important } from "./filter";
  import { total, worst } from "./tasks";

  /** The steps that started ECS tasks or state machines, at most count of them. */
  let { summary, count }: { summary: TaskSummary; count: number } = $props();

  const icons: Record<string, IconName> = { failed: "cross", running: "refresh", aborted: "stop", succeeded: "ok", started: "ok" };
  const steps = $derived([
    ...(summary.steps ?? []).map((s) => ({ ...s, kind: "tasks" })),
    // A step whose state machines ran tasks is there already.
    ...(summary.executions ?? [])
      .filter((e) => !summary.steps?.some((s) => s.step === e.step))
      .map((s) => ({ ...s, kind: "executions" })),
  ]);
  const shown = $derived(important(steps, count));
</script>

<div>
  {#each shown as s (s.step)}
    {const state = $derived(worst(s.counts))}
    <span class={[state, s.kind]} title={describe(s)}>
      <Icon name={icons[state]} size={11} /><span class="step">{s.step}</span><b>{number(total(s.counts))}×</b>
    </span>
  {/each}
  {#if steps.length > shown.length}
    <span class="more" title={steps.filter((s) => !shown.includes(s)).map(describe).join("\n")}>
      {t("tasks.more", { count: String(steps.length - shown.length) })}
    </span>
  {/if}
</div>

<style>
  div {
    display: flex;
    gap: 4px;
    overflow: hidden;
  }
  div > span {
    min-width: 0;
    padding: 1px 7px;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    border-radius: var(--radius-control);
    background: var(--improved-bg);
    font-size: 11px;
    white-space: nowrap;
  }
  .step {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  b {
    color: var(--improved);
  }
  div > .executions {
    background: var(--subs-bg);
  }
  .executions b {
    color: var(--subs);
  }
  .failed :global(svg) {
    color: var(--bad);
  }
  .succeeded :global(svg) {
    color: var(--ok);
  }
  div > .more {
    flex: none;
    border: 1px solid var(--line);
    background: transparent;
  }
</style>
