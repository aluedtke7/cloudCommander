<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import type { Data } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import Button from "../lib/Button.svelte";
  import { dateTime, shortName } from "../lib/format";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import StageTag from "../lib/StageTag.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import type { Chosen } from "./ExecutionPicker.svelte";

  /** Says which execution the data below comes from, and which run of the step. */
  let {
    source,
    data,
    text,
    onrun,
  }: {
    source: Chosen;
    data: Data | undefined;
    /** What to copy. */
    text: string;
    onrun: (run: number) => void;
  } = $props();

  let copied = $state("");

  async function copy() {
    await Clipboard.SetText(text);
    copied = text;
  }

  function choose(input: HTMLInputElement, runs: number) {
    const run = Math.min(Math.max(1, Math.trunc(input.valueAsNumber || 1)), runs);
    input.value = String(run);
    onrun(run - 1);
  }
</script>

<div class="source">
  <StageTag stage={source.stage} />
  <strong title={source.execution.name}>{shortName(source.execution.name)}</strong>
  <StatusLabel status={source.execution.status} />
  <span class="muted">{dateTime(new Date(source.execution.started), preferences.view.activeLanguage)}</span>
  {#if data && data.runs > 1}
    <label>
      {t("data.run")}
      <input
        class="control"
        type="number"
        min="1"
        max={data.runs}
        value={data.run + 1}
        onchange={(e) => choose(e.currentTarget, data.runs)}
      />
      {t("data.runOf", { count: number(data.runs) })}
    </label>
  {/if}
  <span class="end"></span>
  <Button disabled={!text} onclick={copy}>{t(text && copied === text ? "data.copied" : "data.copy")}</Button>
</div>

<style>
  .source {
    min-width: 0;
    padding: 6px 12px;
    display: flex;
    flex-wrap: wrap;
    align-content: center;
    align-items: center;
    gap: 6px 9px;
    white-space: nowrap;
  }
  .source > strong {
    max-width: 220px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .end {
    flex: 1;
  }
  label {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  input {
    width: 68px;
  }
</style>
