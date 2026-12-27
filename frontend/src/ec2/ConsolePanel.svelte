<script lang="ts">
  import type { Console } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ec2";
  import Button from "../lib/Button.svelte";
  import { dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import type { Loader } from "../lib/loader.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { consoleLines } from "./instances";

  /** What an instance has written to its console. It begins at the end. */
  let { output, expanded = $bindable(), retry }: { output: Loader<Console>; expanded: boolean; retry: () => void } = $props();

  let scroll = $state<HTMLElement>();
  const lines = $derived(consoleLines(output.value?.text ?? ""));
  $effect(() => {
    void [lines, expanded];
    if (scroll) scroll.scrollTop = scroll.scrollHeight;
  });
</script>

<div class="panel">
  <div class="bar">
    <strong>{t("console.title")}</strong>
    {#if output.value?.updated}
      <span class="muted" title={t("console.updated.note")}>{t("console.updated", { time: dateTime(new Date(output.value.updated), preferences.view.activeLanguage) })}</span>
    {/if}
    <span class="end"></span>
    <Button disabled={!lines.length && !expanded} onclick={() => (expanded = !expanded)}>{t(expanded ? "console.less" : "console.more")}</Button>
  </div>
  {#if output.error}<Problem error={output.error} {retry} />{/if}
  <div class="scroll" bind:this={scroll}>
    {#each lines as line, i (i)}
      <div class={["line", line.level]}>{#if line.level}<Icon name={line.level === "error" ? "cross" : "warning"} size={11} />{/if}<span>{line.text}</span></div>
    {:else}
      {#if !output.error}<p role="status">{t(output.value ? "console.none" : "list.loading")}</p>{/if}
    {/each}
  </div>
</div>

<style>
  .panel {
    min-width: 0;
  }
  .end {
    flex: 1;
  }
  .scroll {
    padding: 6px 0;
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.5;
    user-select: text;
    -webkit-user-select: text;
  }
  .line {
    min-height: 1.5em;
    padding: 0 12px;
    display: flex;
    align-items: baseline;
    gap: 6px;
    border-left: 3px solid transparent;
  }
  .line span {
    min-width: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .error {
    border-left-color: var(--bad);
    background: var(--bad-bg);
  }
  .warn {
    border-left-color: var(--warn);
    background: var(--warn-bg);
  }
  p {
    font-family: var(--font);
  }
</style>
