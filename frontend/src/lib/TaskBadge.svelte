<script lang="ts">
  import Icon from "./Icon.svelte";
  import { preferences, t } from "./preferences.svelte";

  /** The number of ECS tasks, or of state machines that were started. */
  let {
    kind = "tasks",
    count,
    approximate = false,
    label = false,
    details = "",
  }: {
    kind?: "tasks" | "executions";
    count: number;
    approximate?: boolean;
    label?: boolean;
    /** More lines for the tooltip. */
    details?: string;
  } = $props();
  const keys = $derived(
    kind === "tasks"
      ? ({ one: "tasks.one", many: "tasks.many", unit: "tasks.unit" } as const)
      : ({ one: "subs.one", many: "subs.many", unit: "subs.unit" } as const),
  );
  const number = $derived((approximate ? "≈ " : "") + count.toLocaleString(preferences.view.activeLanguage));
  const text = $derived(t(count === 1 ? keys.one : keys.many, { count: number }));
  const title = $derived([approximate ? t("tasks.approximate", { text }) : text, details].filter(Boolean).join("\n"));
</script>

<span class={kind} {title}>
  <Icon name={kind === "tasks" ? "box" : "flow"} size={12} />{#if label}{text}{:else}{number}<span class="hidden"> {t(keys.unit)}</span>{/if}
</span>

<style>
  span {
    position: relative; /* keeps the hidden text inside of a scrolling list */
    padding: 1px 7px;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    border-radius: var(--radius-control);
    background: var(--improved-bg);
    color: var(--improved);
    font-size: 11px;
    font-weight: 600;
    white-space: nowrap;
  }
  .executions {
    background: var(--subs-bg);
    color: var(--subs);
  }
  .hidden {
    position: absolute;
    left: 0;
    width: 1px;
    height: 1px;
    padding: 0;
    overflow: hidden;
    clip-path: inset(50%);
  }
</style>
