<script lang="ts">
  import { onDestroy, onMount, tick } from "svelte";
  import type { Execution } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, nameOf, shortName } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { lasted, number } from "../lib/localized";
  import { navigation } from "../lib/navigation.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import ExecutionFilters from "./ExecutionFilters.svelte";
  import { executionList } from "./list.svelte";
  import Preview from "./Preview.svelte";
  import SummaryCells from "./SummaryCells.svelte";

  let { stage, stateMachine }: { stage: Stage; stateMachine: string } = $props();

  // The parent creates a new view for every state machine.
  // svelte-ignore state_referenced_locally
  const list = executionList(stage.id, stateMachine);
  const executions = $derived(list.visible);
  const unchecked = $derived(list.unchecked);
  let width = $state(0);
  /** The other columns with their padding, and room for a step. */
  const otherColumns = 690;
  /** Fits the longest name in the fixed-width font, but leaves room for the rest. */
  const nameWidth = $derived.by(() => {
    const characters = executions.reduce((n, e) => Math.max(n, shortName(e.name).length), 16);
    return Math.min(characters * 7.4 + 14, Math.max(130, width - otherColumns));
  });
  /** How many steps fit into the last column, which gets the rest of the width. */
  const chips = $derived(Math.min(3, Math.max(1, Math.floor((width - nameWidth - otherColumns + 80) / 110))));
  const language = $derived(preferences.view.activeLanguage);
  /** Says how many executions the list has, with a plus while there may be more. */
  const count = $derived.by(() => {
    const plus = list.incomplete ? "+" : "";
    const [shown, all] = [executions.length, list.executions.length];
    if (shown !== all) return t("executions.countOf", { count: number(shown) + plus, total: number(all) + plus });
    return t(all === 1 && !plus ? "executions.countOne" : "executions.count", { count: number(all) + plus });
  });
  let scroll = $state<HTMLElement>();
  let observer: IntersectionObserver | undefined;
  onMount(() => {
    list.start().then(() => {
      if (scroll) scroll.scrollTop = list.scrollTop;
    });
  });
  onDestroy(() => {
    list.stop();
    observer?.disconnect();
  });

  /** Asks for the ECS tasks of a row while it is visible. */
  const visible = (execution: Execution) => (row: HTMLElement) => {
    observer ??= new IntersectionObserver(
      (entries) => {
        for (const e of entries) if (e.isIntersecting) list.check(rows.get(e.target)!);
      },
      { root: scroll, rootMargin: "120px" },
    );
    rows.set(row, execution);
    // This also runs for every update of the execution. Observing a row again
    // reports at once whether it is visible.
    observer.observe(row);
    return () => observer?.unobserve(row);
  };
  const rows = new WeakMap<Element, Execution>();

  const selected = $derived(executions.find((e) => e.arn === list.selected));

  /** False between the first click on a row and the preview. */
  let preview = $state(!!list.selected);
  let timer = 0;
  onDestroy(() => clearTimeout(timer));

  function select(e: Execution, clicks: number) {
    if (!selected) preview = false;
    list.selected = e.arn;
    clearTimeout(timer);
    if (preview) return;
    // The preview may cover the row. Wait, in case this is a double click. The
    // keyboard reports no clicks.
    timer = window.setTimeout(
      async () => {
        preview = true;
        await tick();
        scroll?.querySelector("tr.selected")?.scrollIntoView({ block: "nearest" });
      },
      clicks ? 300 : 0,
    );
  }

  function open(e: Execution) {
    navigation.go({ stageId: stage.id, view: "execution", execution: e.arn });
  }
</script>

<div class="view">
  <ViewHeader {stage} title={nameOf(stateMachine)}>
    <span class="muted" role="status">{count}</span>
    {#snippet actions()}
      {#if list.updated}
        <span class="muted">{t("list.updated", { time: list.updated.toLocaleTimeString(language) })}</span>
      {/if}
      <Button
        disabled={list.loading}
        onclick={() => list.refresh()}
        aria-label={t("list.refresh")}
        title={t("list.refresh")}><Icon name="refresh" /></Button
      >
    {/snippet}
  </ViewHeader>
  {#if list.error}<Problem error={list.error} retry={() => list.refresh()} />{/if}
  <div class="panel">
    {#if list.filter}<ExecutionFilters {list} />{/if}
    <div class="scroll" bind:this={scroll} bind:clientWidth={width} onscroll={() => (list.scrollTop = scroll!.scrollTop)}>
      <table style:min-width="{nameWidth + otherColumns}px">
        <thead>
          <tr>
            <th class="status">{t("executions.status")}</th>
            <th style:width="{nameWidth}px">Execution</th>
            <th class="time">{t("executions.started")}</th>
            <th class="time">{t("executions.duration")}</th>
            <th class="tasks">{t("filter.tasks")}</th>
            <th class="subs" title={t("subs.note")}>{t("subs.column")}</th>
            <th>{t("executions.steps")}</th>
          </tr>
        </thead>
        <tbody>
          {#each executions as e (e.arn)}
            <tr class={{ selected: e === selected }} onclick={(event) => select(e, event.detail)} ondblclick={() => open(e)} {@attach visible(e)}>
              <td><StatusLabel status={e.status} /></td>
              <td class="name">
                <button type="button" title={e.name} aria-pressed={e === selected}>
                  {shortName(e.name)}
                </button>
              </td>
              <td title={new Date(e.started).toLocaleString(language)}>{dateTime(new Date(e.started), language)}</td>
              <td>{lasted(e)}</td>
              <SummaryCells tasks={list.tasks(e)} {chips} />
            </tr>
          {/each}
        </tbody>
      </table>
      {#if list.filter && !list.loading && !list.error && !executions.length && !unchecked}
        <p>{t(list.executions.length ? "list.noMatch" : "executions.none")}</p>
      {/if}
      {#if list.loading || unchecked}
        <p role="status">
          {unchecked && !list.loading
            ? t("executions.checking", { count: String(unchecked) })
            : t("executions.loading", { count: String(list.executions.length) })}
        </p>
      {:else if list.more}
        <p>
          {t("executions.incomplete", { count: String(list.executions.length) })}
          <Button onclick={() => list.loadMore()}>{t("executions.more")}</Button>
        </p>
      {/if}
    </div>
  </div>
  {#if selected && preview}
    {#key selected.arn}
      <Preview
        {stage}
        execution={selected}
        updated={list.updated}
        onopen={() => open(selected)}
        onclose={() => (list.selected = "")}
      />
    {/key}
  {/if}
</div>

<style>
  tbody tr.selected {
    background: var(--selected);
  }
  .status {
    width: 124px;
  }
  td.name button {
    max-width: 100%;
    display: block; /* a flexbox would cut the name without an ellipsis */
    overflow: hidden;
    font-family: var(--mono);
    font-size: 0.92em;
    text-overflow: ellipsis;
  }
  .time {
    width: 98px;
  }
  .tasks {
    width: 78px;
  }
  .subs {
    width: 100px;
  }
</style>
