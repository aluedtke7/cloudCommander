<script lang="ts">
  import { tick } from "svelte";
  import Button from "../lib/Button.svelte";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import { condense, type Row, type Shown } from "./compare";

  /** Shows the lines of one JSON value, or of two next to each other. */
  let {
    rows,
    sides = ["left"],
    search = "",
    onlyDifferences = false,
  }: { rows: Row[]; sides?: ("left" | "right")[]; search?: string; onlyDifferences?: boolean } = $props();

  // More lines at once make the window slow.
  const step = 1000;
  let limit = $state(step);
  let element: HTMLElement;
  let match = -1;

  const lines = $derived<Shown[]>(onlyDifferences ? condense(rows) : rows);
  const signs = { changed: "≠", added: "+", removed: "−" };
  const query = $derived(search.trim().toLowerCase());

  /** Splits a text so that every second part matches the search. */
  function split(text: string): string[] {
    if (!query) return [text];
    const parts: string[] = [];
    const lower = text.toLowerCase();
    let from = 0;
    for (let at = lower.indexOf(query); at >= 0; at = lower.indexOf(query, from)) {
      parts.push(text.slice(from, at), text.slice(at, at + query.length));
      from = at + query.length;
    }
    return [...parts, text.slice(from)];
  }

  /** Scrolls to a row. */
  export async function show(row: Row) {
    const index = lines.indexOf(row);
    if (index >= limit) limit = index + step;
    await tick();
    element.querySelector(`[data-line="${index}"]`)?.scrollIntoView({ block: "center" });
  }

  /** Scrolls to the next place that matches the search. */
  export async function next() {
    if (!query) return;
    const found = lines.findLastIndex(
      (l) => !("skipped" in l) && sides.some((s) => l[s]?.text.toLowerCase().includes(query)),
    );
    if (found >= limit) limit = found + step;
    await tick();
    const marks = element.querySelectorAll("mark");
    match = marks.length ? (match + 1) % marks.length : -1;
    marks.forEach((m, i) => m.classList.toggle("current", i === match));
    marks[match]?.scrollIntoView({ block: "center" });
  }
</script>

<div class="rows" bind:this={element} style:--sides={sides.length}>
  {#each lines.slice(0, limit) as line, i (i)}
    {#if "skipped" in line}
      <p>{t("data.skipped", { count: number(line.skipped) })}</p>
    {:else}
      <div class="row" data-line={i}>
        {#each sides as side (side)}
          {const content = $derived(line[side])}
          <span class={["number", { changed: line.change && content }]}>{content?.line}</span>
          <span
            class={["sign", { changed: line.change && content }]}
            title={line.change && content && t(`data.${line.change}`)}>{line.change && content ? signs[line.change] : ""}</span
          >
          <code class={{ changed: line.change && content, empty: line.change && !content }}
            >{#each split(content?.text ?? "") as part, j (j)}{#if j % 2}<mark>{part}</mark>{:else}{part}{/if}{/each}</code
          >
        {/each}
      </div>
    {/if}
  {/each}
  {#if lines.length > limit}
    <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
  {/if}
</div>

<style>
  .rows {
    padding: 6px 0;
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.6;
  }
  .row {
    display: grid;
    grid-template-columns: repeat(var(--sides), 44px 18px minmax(0, 1fr));
  }
  .number {
    text-align: right;
    color: var(--muted);
  }
  .sign {
    text-align: center;
    color: var(--warn);
    font-weight: 700;
  }
  code {
    padding-right: 10px;
    font: inherit;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  .changed {
    background: var(--warn-bg);
  }
  code.changed {
    font-weight: 600;
  }
  .empty {
    background: var(--panel);
  }
  mark {
    border-radius: 2px;
    background: var(--selected);
    color: inherit;
    outline: 1px solid var(--accent);
  }
  mark:global(.current) {
    background: var(--accent);
    color: var(--accent-text);
  }
  p {
    padding: 4px 12px;
    background: var(--panel);
    color: var(--muted);
    text-align: center;
  }
</style>
