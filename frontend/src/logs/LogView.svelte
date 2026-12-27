<script lang="ts">
  import { Clipboard, System } from "@wailsio/runtime";
  import { onDestroy, tick, untrack } from "svelte";
  import type { LogSource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { Service as Logs } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/logs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { nameOf } from "../lib/format";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import Pill from "../lib/Pill.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { rowKeys } from "../lib/rowKeys.svelte";
  import { stages } from "../lib/stages.svelte";
  import { usePane, type Pane } from "../lib/workspace.svelte";
  import { findJson } from "./entryJson";
  import JsonDialog from "./JsonDialog.svelte";
  import { findLevel, type Level, type LogLine } from "./lines";
  import { maxStreams, type LogReader } from "./logLines.svelte";
  import { logSaving } from "./logSaving.svelte";
  import { useLogMenu, type LogCommand } from "./menu.svelte";
  import SaveLog from "./SaveLog.svelte";

  /** Shows log lines, and new ones while something may still write them. */
  let {
    stage,
    open,
    name,
    stateMachine,
  }: {
    stage: Stage;
    /** Creates what reads the lines. */
    open: (pane: Pane) => LogReader;
    /** How to name a file with these logs. */
    name: string;
    /** The ARN of the state machine that remembers which container the user has chosen. */
    stateMachine?: string;
  } = $props();

  // The parent creates a new view for other sources.
  // svelte-ignore state_referenced_locally
  const logs = open(usePane());
  untrack(() => logs.start());
  onDestroy(() => {
    logs.stop();
    clearTimeout(landing);
    menu.leave();
  });
  // The menus of the app have the same commands, with shortcuts.
  const menu = useLogMenu(run);
  const [next, previous] = System.IsMac() ? ["⌘G", "⇧⌘G"] : ["F8", "⇧F8"];

  /** More lines at once make the window slow. */
  const step = 1000;
  /** Lines above the one the user jumps to. */
  const margin = 100;
  /** How far a jump goes back in one click. */
  const maxOlderPages = 5;
  let limit = $state(step);
  let search = $state("");
  /** The index of the source to show, or undefined for all. */
  let only = $state<number>();
  let scroll: HTMLElement;
  let atEnd = true;
  /** Scrolling by a jump must not count as the user being at the end. */
  let jumping = false;
  let landing = 0;
  /** Levels to jump to. */
  let wanted = $state<Level[]>(["error", "warn"]);
  /** The ID of the marked line: the user has jumped to it, or clicked on it. */
  let current = $state<number>();

  /** Containers the user has chosen before, until one of them is shown again. */
  let remembered = $state.raw<string[]>([]);
  // svelte-ignore state_referenced_locally
  if (stateMachine) Logs.Containers(stage.id, stateMachine).then((names) => (remembered = names ?? []));
  $effect(() => {
    if (!remembered.length || !logs.sources.length) return;
    const { followed, sources } = logs;
    const name = remembered.find((name) => followed.some((i) => sources[i].container === name));
    if (name && followed.length > 1) only = followed.find((i) => sources[i].container === name);
    remembered = [];
  });

  function chooseSource(index: number | undefined) {
    startOver();
    only = index;
    remembered = [];
    if (!stateMachine) return;
    const chosen = index === undefined ? "" : logs.sources[index].container;
    // Not worth a message: the choice still holds for this view.
    Logs.ChooseContainer(stage.id, stateMachine, chosen, logs.sources.map((s) => s.container)).catch(() => {});
  }

  const language = $derived(preferences.view.activeLanguage);
  const query = $derived(search.trim().toLowerCase());
  const found = $derived(
    logs.lines.filter((l) => (only === undefined || l.source === only) && (!query || l.message.toLowerCase().includes(query))),
  );
  const lines = $derived(found.slice(-limit));
  const targets = $derived(found.filter((l) => l.level && wanted.includes(l.level)));
  const position = $derived(targets.findIndex((l) => l.id === current) + 1);
  const problems = $derived(logs.sources.filter((s) => s.problem));
  const following = $derived.by(() => {
    void stages.now; // the task may have ended some time ago
    void logs.lines;
    return logs.following;
  });

  /** Names a source as briefly as possible. */
  function label(source: LogSource): string {
    const id = nameOf(source.task).slice(0, 8);
    const manyContainers = new Set(logs.sources.map((s) => s.container)).size > 1;
    if (logs.sources.every((s) => s.task === source.task)) return source.container;
    return manyContainers ? `${id} ${source.container}` : id;
  }

  // Lines must not leave at the top while the user reads further up.
  let known = 0;
  $effect.pre(() => {
    const count = found.length;
    untrack(() => {
      if (!atEnd && count > known) limit += count - known;
      known = count;
    });
  });

  /** Begins at the end again, because other lines are shown now. */
  function startOver() {
    atEnd = true;
    limit = step;
  }

  // New lines stay in view as long as the user has not scrolled up.
  $effect(() => {
    void lines;
    if (atEnd) scroll.scrollTop = scroll.scrollHeight;
  });

  async function showOlder() {
    const putBack = holdPlace();
    if (found.length <= limit) await logs.loadOlder(only);
    limit += step;
    await putBack();
  }

  /** Remembers a visible line. The result puts it back where it was, after lines were added above. */
  function holdPlace(): () => Promise<void> {
    const row = [...scroll.querySelectorAll<HTMLElement>(".line")].find((r) => r.offsetTop + r.offsetHeight > scroll.scrollTop);
    const distance = row && row.offsetTop - scroll.scrollTop;
    return async () => {
      await tick();
      if (row?.isConnected) scroll.scrollTop = row.offsetTop - distance!;
    };
  }

  /** The part of found that is on the screen, as the indexes of its first and last line. */
  function onScreen(): [first: number, last: number] {
    const hidden = found.length - lines.length;
    const rows = [...scroll.querySelectorAll<HTMLElement>(".line")];
    const first = rows.findIndex((r) => r.offsetTop + r.offsetHeight > scroll.scrollTop);
    const last = rows.findLastIndex((r) => r.offsetTop < scroll.scrollTop + scroll.clientHeight);
    return [hidden + first, hidden + last];
  }

  /** Goes on from the last jump, or from what is on the screen if the user has moved on. */
  function origin(direction: 1 | -1): number {
    const [first, last] = onScreen();
    const at = found.findIndex((l) => l.id === current);
    if (at >= first && at <= last && at >= 0) return at;
    return direction > 0 ? first - 1 : last + 1;
  }

  /**
   * Looks for a line in found, from a position in one direction. Further up there may be some
   * that are not loaded yet. Returns -1 if there is none.
   */
  async function seek(from: number, direction: 1 | -1, find: (from: number) => number): Promise<number> {
    let index = find(from);
    for (let page = 0; index < 0 && direction < 0 && logs.hasOlder(only) && page < maxOlderPages; page++) {
      const line = found[from];
      const putBack = holdPlace();
      await logs.loadOlder(only);
      await putBack();
      from = line ? found.indexOf(line) : found.length;
      index = find(from);
    }
    return index;
  }

  /** Marks a line and scrolls to it. The dialog shows it too, if it is open. */
  async function goTo(index: number, block: ScrollLogicalPosition) {
    current = found[index].id;
    if (opened) opened = found[index];
    atEnd = false;
    limit = Math.max(limit, found.length - index + margin);
    jumping = true;
    await tick();
    scroll.querySelector(".current")?.scrollIntoView({ block });
    // The scroll event comes a moment later.
    clearTimeout(landing);
    landing = window.setTimeout(() => (jumping = false), 200);
  }

  /** Jumps to the previous or next line that is a warning or an error. */
  async function jump(direction: 1 | -1) {
    const index = await seek(origin(direction), direction, (from) => findLevel(found, wanted, from, direction));
    if (index >= 0) goTo(index, "center");
  }

  /** Goes to the previous or next line. Without a marked one, it begins with those on the screen. */
  async function stepLine(direction: 1 | -1) {
    if (logs.loadingOlder) return; // a held key repeats faster than lines are loaded
    const at = found.findIndex((l) => l.id === current);
    // The line in the dialog may have left at the top, and everything before it.
    if (at < 0 && opened && direction < 0) return;
    const wasOpen = !!opened;
    const from = at < 0 && !opened ? origin(direction) : at;
    const index = await seek(from, direction, (from) => (found[from + direction] ? from + direction : -1));
    if (index >= 0 && wasOpen === !!opened) goTo(index, "nearest");
  }

  const marked = $derived(found.find((l) => l.id === current));
  const markedJson = $derived(marked && findJson(marked.message));
  $effect(() => {
    menu.setJson(!!markedJson);
  });
  /** The line that the dialog shows. */
  let opened = $state.raw<LogLine>();
  const save = () => logSaving.save(stage.id, savable, fileName);

  function run(command: LogCommand) {
    if (command === "next") jump(1);
    else if (command === "previous") jump(-1);
    else if (command === "save") save();
    else if (command === "copy") copy();
    else if (markedJson) opened = marked;
  }

  /** What the user had selected before the click that opens the menu. WebKit then selects a word itself. */
  let selection = "";

  function rememberSelection(e: MouseEvent & { currentTarget: HTMLElement }) {
    if (e.button !== 2 && !e.ctrlKey) return;
    const selected = getSelection();
    // Something may still be selected elsewhere in the window.
    selection = selected?.containsNode(e.currentTarget, true) ? selected.toString() : "";
  }

  /** Marks a line and chooses the menu that Wails opens for it. */
  function prepareMenu(e: MouseEvent & { currentTarget: HTMLElement }, line: LogLine) {
    current = line.id;
    if (!selection) getSelection()?.removeAllRanges();
    e.currentTarget.style.setProperty("--custom-contextmenu", findJson(line.message) ? "log-entry-json" : "log-entry");
  }

  /** Copies the selected text, or the marked entry. */
  function copy() {
    const text = selection || marked?.message;
    if (text) Clipboard.SetText(text);
  }

  /** What to save: the chosen source, or all of them, even those that are not followed. */
  const savable = $derived(
    logs.sources
      .filter((s, i) => !s.problem && (only === undefined || only === i))
      .map((s) => ({ label: label(s), stream: { region: s.region, group: s.group, name: s.stream } })),
  );
  const fileName = $derived(only === undefined ? name : `${name}_${label(logs.sources[only]).replace(" ", "-")}`);

  function toggle(level: Level) {
    wanted = wanted.includes(level) ? wanted.filter((l) => l !== level) : [...wanted, level];
  }

  function time(line: LogLine): string {
    return new Date(line.time).toLocaleTimeString(language, {
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      fractionalSecondDigits: 3,
    });
  }
</script>

<div class="logs">
  <div class="filters">
    {#if logs.readable.length > 1}
      <Pill pressed={only === undefined} onclick={() => chooseSource(undefined)}>{t("flow.filter.all")}</Pill>
      {#each logs.followed as i (i)}
        <Pill pressed={only === i} onclick={() => chooseSource(i)}>{label(logs.sources[i])}</Pill>
      {/each}
    {/if}
    <span class="jumps" role="group" aria-label={t("logs.jumps")}>
      {#each [["error", "cross"], ["warn", "warning"]] as const as [level, icon] (level)}
        {const count = $derived(found.filter((l) => l.level === level).length)}
        <Pill pressed={wanted.includes(level)} onclick={() => toggle(level)}>
          <span class={["level", level]}><Icon name={icon} size={12} />{t(`logs.level.${level}`)}</span>
          {number(count)}
        </Pill>
      {/each}
      <Button disabled={!targets.length && !logs.hasOlder(only)} onclick={() => jump(-1)} aria-label={t("logs.previous")} title="{t("logs.previous")} ({previous})">
        <Icon name="up" size={13} />
      </Button>
      <Button disabled={!targets.length} onclick={() => jump(1)} aria-label={t("logs.next")} title="{t("logs.next")} ({next})">
        <Icon name="down" size={13} />
      </Button>
      {#if position}<span class="muted" role="status">{t("logs.position", { count: number(position), total: number(targets.length) })}</span>{/if}
    </span>
    <input
      class="control search"
      type="search"
      placeholder={t("logs.search")}
      aria-label={t("logs.search")}
      value={search}
      oninput={(e) => (startOver(), (search = e.currentTarget.value))}
    />
    <span class="muted" role="status">
      {t(query || only !== undefined ? "logs.countOf" : "logs.count", { count: number(found.length), total: number(logs.lines.length) })}
    </span>
    {#if logs.savable}<SaveLog disabled={!savable.length} onsave={save} />{/if}
    {#if !logs.live}
      <Button onclick={() => logs.setLive(true)}>{t("logs.resume")}</Button>
    {:else if following}
      <span class="live">{t("logs.live")}</span>
      <Button onclick={() => logs.setLive(false)}>{t("logs.pause")}</Button>
    {:else}
      <span class="muted">{t("logs.ended")}</span>
    {/if}
  </div>
  {#if logs.error}<Problem error={logs.error} retry={() => logs.retry()} />{/if}
  <div
    class="lines"
    bind:this={scroll}
    {@attach rowKeys(`log|${name}`, stepLine)}
    onscroll={({ currentTarget: c }) => (atEnd = !jumping && c.scrollHeight - c.scrollTop - c.clientHeight < 30)}
  >
    {#each problems as p (p.task + p.container)}
      <p>{t(`logs.problem.${p.problem}` as Key, { container: p.container })}</p>
    {/each}
    {#if logs.readable.length > maxStreams}<p>{t("logs.limited", { count: String(maxStreams) })}</p>{/if}
    {#if logs.trimmed && found.length <= limit}
      <p>{t("logs.trimmed")}</p>
    {:else if logs.lines.some((l) => only === undefined || l.source === only)}
      {const atStart = $derived(found.length <= limit && !logs.hasOlder(only))}
      <p>
        <Button disabled={atStart || logs.loadingOlder} onclick={showOlder}>
          {t(logs.loadingOlder ? "list.loading" : atStart ? "logs.start" : "logs.older")}
        </Button>
      </p>
    {/if}
    {#each lines as line (line.id)}
      <!-- The menu of the app offers the same for the keyboard. -->
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
      <div
        class={["line", line.level, { current: line.id === current }]}
        onclick={() => (current = line.id)}
        onmousedown={rememberSelection}
        oncontextmenu={(e) => prepareMenu(e, line)}
      >
        <time title={new Date(line.time).toLocaleString(language)}>{time(line)}</time>
        {#if logs.readable.length > 1}<span class="source">{label(logs.sources[line.source])}</span>{/if}
        <span class="message">{line.message}</span>
      </div>
    {/each}
    {#if logs.loading}
      <p role="status">{t("list.loading")}</p>
    {:else if logs.lines.length && !found.length}
      <p>{t("logs.noMatch")}</p>
    {:else if !logs.lines.length && logs.readable.length && !logs.error}
      <p>{t(following ? "logs.empty" : "logs.none")}</p>
    {/if}
  </div>
</div>

{#if opened}
  <JsonDialog line={opened} time={new Date(opened.time).toLocaleString(language)} onstep={stepLine} onclose={() => (opened = undefined)} />
{/if}

<style>
  .logs {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .filters {
    flex: none;
    padding: 6px 10px;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    border-bottom: 1px solid var(--line);
  }
  .jumps {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .jumps :global(button) {
    height: 26px;
    padding: 0 8px;
  }
  .level {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .level.error {
    color: var(--bad);
  }
  .level.warn {
    color: var(--warn);
  }
  .live {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--ok);
    font-weight: 600;
  }
  .live::before {
    content: "";
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: currentColor;
  }
  .lines {
    position: relative; /* the lines measure their distance from here */
    flex: 1;
    min-height: 0;
    padding: 4px 0;
    overflow: auto;
    background: var(--panel);
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.55;
    user-select: text;
    -webkit-user-select: text;
  }
  .line {
    padding: 0 12px;
    display: flex;
    gap: 12px;
    border-left: 3px solid transparent;
  }
  .line.error {
    border-left-color: var(--bad);
    background: var(--bad-bg);
  }
  .line.warn {
    border-left-color: var(--warn);
    background: var(--warn-bg);
  }
  .line.current {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  time,
  .source {
    flex: none;
    color: var(--muted);
  }
  .message {
    min-width: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  p {
    padding: 8px 12px;
    color: var(--muted);
    font-family: var(--font);
    text-align: center;
  }
</style>
