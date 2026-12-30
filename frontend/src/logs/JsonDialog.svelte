<script lang="ts">
  import JsonWindow from "../lib/JsonWindow.svelte";
  import { t } from "../lib/preferences.svelte";
  import { findJson } from "./entryJson";

  /** Shows the JSON of a log entry in a readable form, on top of the window. Entries without JSON are shown as they are. */
  let {
    line,
    time,
    onstep,
    onclose,
  }: {
    line: { id: number | string; message: string };
    time: string;
    /** The user wants to see the previous or next entry. */
    onstep: (direction: 1 | -1) => void;
    onclose: () => void;
  } = $props();

  const entry = $derived(findJson(line.message));

  function step(e: KeyboardEvent) {
    if (e.shiftKey || e.altKey || e.ctrlKey || e.metaKey) return;
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault(); // or the text scrolls as well
    onstep(e.key === "ArrowDown" ? 1 : -1);
  }
</script>

<svelte:window onkeydown={step} />

<JsonWindow id={line.id} title={t(entry ? "json.title" : "json.none")} subtitle={time} announce text={line.message} json={entry?.json} before={entry?.before} after={entry?.after} {onclose} />
