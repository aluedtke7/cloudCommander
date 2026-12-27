<script lang="ts">
  import { Browser } from "@wailsio/runtime";
  import Button from "../lib/Button.svelte";
  import { readMarkdown, type Span } from "./markdown";

  /** Shows a text widget. */
  let { text }: { text: string } = $props();
</script>

{#snippet line(spans: Span[])}
  {#each spans as { text, style, link, button }, i (i)}
    {#if link && button}
      <Button title={link} onclick={() => Browser.OpenURL(link)}>{text}</Button>
    {:else if link}
      <button type="button" class="link" title={link} onclick={() => Browser.OpenURL(link)}>{text}</button>
    {:else if style}
      <svelte:element this={style}>{text}</svelte:element>
    {:else}{text}{/if}
  {/each}
{/snippet}

<div>
  {#each readMarkdown(text) as block, i (i)}
    {#if block.kind === "heading"}
      <h2 class="level{Math.min(3, block.level)}">{@render line(block.spans)}</h2>
    {:else if block.kind === "list"}
      <svelte:element this={block.ordered ? "ol" : "ul"}>{#each block.items as item, n (n)}<li>{@render line(item)}</li>{/each}</svelte:element>
    {:else if block.kind === "code"}
      <pre>{block.text}</pre>
    {:else if block.kind === "table"}
      <table>
        <thead><tr>{#each block.head as cell, n (n)}<th>{@render line(cell)}</th>{/each}</tr></thead>
        <tbody>{#each block.rows as row, n (n)}<tr>{#each row as cell, m (m)}<td>{@render line(cell)}</td>{/each}</tr>{/each}</tbody>
      </table>
    {:else if block.kind === "rule"}
      <hr />
    {:else}
      <p>{@render line(block.spans)}</p>
    {/if}
  {/each}
</div>

<style>
  div {
    padding: 10px 14px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  h2 {
    font-size: inherit;
  }
  .level1 {
    font-size: 17px;
  }
  .level2 {
    font-size: 15px;
  }
  ul,
  ol {
    margin: 0;
    padding-left: 20px;
  }
  pre,
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  pre {
    margin: 0;
    white-space: pre-wrap;
  }
  /* These win over the tables of lists, which cut their cells. */
  div table {
    width: auto;
    table-layout: auto;
  }
  div th,
  div td {
    height: auto;
    padding: 3px 14px 3px 0;
    white-space: normal;
    text-align: left;
    background: transparent;
  }
  hr {
    width: 100%;
    margin: 0;
    border: 0;
    border-top: 1px solid var(--line);
  }
  .link {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
    text-align: left;
  }
</style>
