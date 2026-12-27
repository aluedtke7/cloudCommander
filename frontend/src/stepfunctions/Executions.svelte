<script lang="ts">
  import { onDestroy, onMount, tick } from "svelte";
  import type { Execution } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, nameOf, shortName } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { lasted, number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, neighbour, RowCursor, rowKeys } from "../lib/rowKeys.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { resourceOf } from "../lib/routes";
  import { usePane, workspace } from "../lib/workspace.svelte";
  import ExecutionFilters from "./ExecutionFilters.svelte";
  import { Hover } from "./hover.svelte";
  import InputPopover from "./InputPopover.svelte";
  import { executionList } from "./list.svelte";
  import Preview from "./Preview.svelte";
  import StartDialog from "./StartDialog.svelte";
  import SummaryCells from "./SummaryCells.svelte";

  const pane = usePane();
  let { stage, stateMachine }: { stage: Stage; stateMachine: string } = $props();

  // The parent creates a new view for every state machine.
  // svelte-ignore state_referenced_locally
  const list = executionList(stage.id, stateMachine);
  const executions = $derived(list.visible);
  const unchecked = $derived(list.unchecked);
  const unsearched = $derived(list.unsearched);
  const unreadable = $derived(list.unreadable);
  /** Whether the user is asked for the input of a new execution. */
  let starting = $state(false);
  let width = $state(0);
  /** The other columns with their padding, and room for a step. */
  const otherColumns = 690;
  /** In half a window, related columns share one. */
  const compact = $derived(width > 0 && width < 760);
  /** Fits the longest name in the fixed-width font, but leaves room for the rest. */
  const nameWidth = $derived.by(() => {
    const characters = executions.reduce((n, e) => Math.max(n, shortName(e.name).length), 16);
    return Math.min(characters * 7.4 + 14, Math.max(130, width - otherColumns));
  });
  /** How many steps fit into the last column, which gets the rest of the width. */
  const chips = $derived(Math.min(3, Math.max(1, Math.floor((compact ? width - 290 : width - nameWidth - otherColumns + 80) / 110))));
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
    // The list and the pane that follows it may be new, or restored.
    const followed = pane.follower?.navigation.current;
    if (followed?.view === "execution") {
      list.selected = followed.execution;
      preview = true; // for the time after that pane is closed
    }
    list.start(pane).then(async () => {
      if (scroll) scroll.scrollTop = list.scrollTop;
      await tick();
      if (pane.follower) showSelected();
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

  function onscroll() {
    list.scrollTop = scroll!.scrollTop;
    hover.close();
  }

  const selected = $derived(executions.find((e) => e.arn === list.selected));

  /** False between the first click on a row and the preview. */
  let preview = $state(!!list.selected);
  let timer = 0;
  onDestroy(() => clearTimeout(timer));

  function select(e: Execution, clicks: number) {
    cursor.stop();
    if (!selected) preview = false;
    list.selected = e.arn;
    clearTimeout(timer);
    if (pane.follower) return pane.follower.navigation.replace(routeOf(e));
    if (preview) return;
    // The preview may cover the row. Wait, in case this is a double click. The
    // keyboard reports no clicks.
    timer = window.setTimeout(
      async () => {
        preview = true;
        await tick();
        showSelected();
      },
      clicks ? 300 : 0,
    );
  }

  const cursor = new RowCursor();
  onDestroy(() => cursor.stop());
  /** The ARN of the marked execution. It is shown once the key rests. */
  const marked = $derived(cursor.pending || list.selected);

  function step(direction: 1 | -1) {
    const next = neighbour(executions, executions.find((e) => e.arn === marked), direction);
    if (!next) return;
    hover.close();
    cursor.moveTo(next.arn, () => select(next, 0));
  }

  function showSelected() {
    scroll?.querySelector("tr.selected")?.scrollIntoView({ block: "nearest" });
  }

  /** The ARN of the execution whose input is shown beside the pointer. */
  const hover = new Hover<string>();
  const hovered = $derived(executions.find((e) => e.arn === hover.shown?.item));
  onDestroy(() => hover.close());

  function point(e: Execution, event: MouseEvent) {
    // Parts with a tooltip of their own keep it.
    if (event.buttons || (event.target as Element).closest("[title]")) hover.leave();
    else hover.over(e.arn, { x: event.clientX, y: event.clientY });
  }

  const routeTo = (execution: string): Route => ({ stageId: stage.id, view: "execution", execution });
  const routeOf = (e: Execution) => routeTo(e.arn);

  function onstarted(execution: string) {
    if (!pane.follower) return pane.navigation.go(routeTo(execution));
    list.selected = execution;
    pane.follower.navigation.replace(routeTo(execution));
    list.refresh();
  }

  function open(e: Execution) {
    // The clicks have selected it, so it is next to the list already.
    if (!pane.follower) pane.navigation.go(routeOf(e));
  }
</script>

<div class="view">
  <ViewHeader {stage} title={nameOf(stateMachine)} resource={resourceOf({ stageId: stage.id, view: "executions", stateMachine })}>
    <span class="muted" role="status">{count}</span>
    {#snippet actions()}
      {#if stage.protection !== Protection.ProtectionReadOnly}
        <Button primary onclick={() => (starting = true)}>{t("start.action")}</Button>
      {/if}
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
    <div class="scroll" bind:this={scroll} bind:clientWidth={width} {onscroll} {@attach rowKeys(`executions|${stage.id}|${stateMachine}`, step)}>
      <table class={{ compact }} style:min-width="{compact ? 400 : nameWidth + otherColumns}px">
        <thead>
          <tr>
            {#if compact}
              <th class="status">{t("executions.statusAndDuration")}</th>
              <th class="start">Execution</th>
              <th>{t("executions.startedTasks")}</th>
            {:else}
              <th class="status">{t("executions.status")}</th>
              <th style:width="{nameWidth}px">Execution</th>
              <th class="time">{t("executions.started")}</th>
              <th class="time">{t("executions.duration")}</th>
              <th class="tasks">{t("filter.tasks")}</th>
              <th class="subs" title={t("subs.note")}>{t("subs.column")}</th>
              <th>{t("executions.steps")}</th>
            {/if}
          </tr>
        </thead>
        <tbody>
          {#each executions as e (e.arn)}
            <tr
              class={{ selected: e.arn === marked }}
              onclick={(event) => select(e, event.detail)}
              ondblclick={() => open(e)}
              oncontextmenu={(event) => offerPlaces(event, routeOf(e))}
              onmousemove={(event) => point(e, event)}
              onmouseleave={() => hover.leave()}
              onmousedown={() => hover.dismiss(e.arn)}
              {@attach visible(e)}
              {@attach e.arn === cursor.pending && follow}
            >
              <td><StatusLabel status={e.status} />{#if compact}<small>{lasted(e)}</small>{/if}</td>
              <td class="name">
                <button type="button" aria-pressed={e.arn === marked}>
                  {shortName(e.name)}
                </button>
                {#if compact}<small>{dateTime(new Date(e.started), language)}</small>{/if}
              </td>
              {#if !compact}
                <td>{dateTime(new Date(e.started), language)}</td>
                <td>{lasted(e)}</td>
              {/if}
              <SummaryCells tasks={list.tasks(e)} {chips} {compact} />
            </tr>
          {/each}
        </tbody>
      </table>
      {#if list.filter && !list.loading && !list.error && !executions.length && !unchecked && !unsearched}
        <p>{t(list.executions.length ? "list.noMatch" : "executions.none")}</p>
      {/if}
      {#if unreadable}
        <p>
          {t("executions.unreadable", { count: number(unreadable) })}
          <Button onclick={() => list.retryInputs()}>{t("problem.retry")}</Button>
        </p>
      {/if}
      {#if list.loading}
        <p role="status">{t("executions.loading", { count: String(list.executions.length) })}</p>
      {:else if unsearched}
        <p role="status">{t("executions.searching", { count: number(unsearched) })}</p>
      {:else if unchecked}
        <p role="status">{t("executions.checking", { count: String(unchecked) })}</p>
      {:else if list.more}
        <p>
          {t("executions.incomplete", { count: String(list.executions.length) })}
          <Button onclick={() => list.loadMore()}>{t("executions.more")}</Button>
        </p>
      {/if}
    </div>
  </div>
  {#if selected && preview && !pane.follower}
    {#key selected.arn}
      <Preview
        {stage}
        execution={selected}
        updated={list.updated}
        onopen={() => open(selected)}
        onbeside={pane.tab.full ? undefined : () => workspace.openFollower(routeOf(selected), pane)}
        onclose={() => (list.selected = "")}
      />
    {/key}
  {/if}
</div>

{#if hovered}
  <InputPopover
    {stage}
    execution={hovered}
    at={hover.shown!.at}
    {hover}
  />
{/if}
{#if starting}<StartDialog {stage} {stateMachine} {onstarted} onclose={() => (starting = false)} />{/if}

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
  .compact td {
    height: 44px;
  }
  .compact .status {
    width: 126px;
  }
  .start {
    width: 128px;
  }
  small {
    display: block;
    color: var(--muted);
    font-size: 11px;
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
