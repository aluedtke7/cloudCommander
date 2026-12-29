<script lang="ts">
  import { Browser } from "@wailsio/runtime";
  import type { Snippet } from "svelte";
  import type { Widget } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import Icon from "../lib/Icon.svelte";
  import { t } from "../lib/preferences.svelte";
  import AddToOwn from "./AddToOwn.svelte";
  import AlarmWidget from "./AlarmWidget.svelte";
  import { isHeading } from "./markdown";
  import Markdown from "./Markdown.svelte";
  import MetricWidget from "./MetricWidget.svelte";
  import QueryWidget from "./QueryWidget.svelte";

  /** Shows a widget of CloudWatch, or says why that is not possible. */
  let { stage, widget, range, round, url }: { stage: Stage; widget: Widget; range: Range; round: number; /** The dashboard in the AWS console. */ url: string } = $props();

  const known = $derived(["metric", "alarm", "log", "text"].includes(widget.kind) && !widget.problem);
  /** Whether it only names the widgets below it. */
  const heading = $derived(known && widget.kind === "text" && !widget.title && isHeading(widget.markdown));
  /** What the header says besides the title. */
  const note = $derived(widget.kind === "log" ? "Logs Insights" : widget.region && widget.region !== stage.region ? widget.region : "");
</script>

{#snippet bar(action?: Snippet)}
  <div class="bar">
    <strong title={widget.title}>{widget.title || t(widget.kind === "alarm" ? "alarms.title" : "widget.untitled")}</strong>
    {#if note}<span class="muted">{note}</span>{/if}
    <span class="end"></span>
    {#if known && (widget.kind === "metric" || widget.kind === "alarm")}<AddToOwn {stage} {widget} />{/if}
    {@render action?.()}
  </div>
{/snippet}

<div class={["panel", { heading }]}>
  {#if !(known && widget.kind === "log") && (widget.title || widget.kind !== "text")}{@render bar()}{/if}
  {#if !known}
    <div class="other">
      <p>{widget.problem ? t("widget.broken") : t("widget.unknown", { kind: widget.kind })}</p>
      {#if widget.problem}<p class="muted">{widget.problem}</p>{/if}
      <Button onclick={() => Browser.OpenURL(url)}><Icon name="window" />{t("dashboard.open")}</Button>
    </div>
  {:else if widget.kind === "metric"}
    <MetricWidget {stage} {widget} {range} {round} />
  {:else if widget.kind === "alarm"}
    <AlarmWidget {stage} {widget} {round} />
  {:else if widget.kind === "log"}
    <!-- The result of one query or period must not stand under another one. A new widget asks again once it is seen. -->
    {#key JSON.stringify([widget.region, widget.query, range])}<QueryWidget {stage} {widget} {range} {bar} />{/key}
  {:else}
    <div class="scroll"><Markdown text={widget.markdown} /></div>
  {/if}
</div>

<style>
  .panel {
    min-width: 0;
  }
  .panel.heading {
    border-color: transparent;
    background: transparent;
  }
  /* A row is too low for the space around other texts, which would make it scroll. */
  .panel.heading > .scroll {
    display: flex;
    flex-direction: column;
  }
  .panel.heading > .scroll > :global(div) {
    margin-block: auto;
    padding-block: 0;
  }
  .panel > .bar {
    min-height: 38px;
    box-sizing: border-box;
    flex-wrap: nowrap;
  }
  strong,
  .bar > .muted {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .end {
    flex: 1;
  }
  .other {
    min-height: 0;
    padding: 10px 14px;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    overflow: auto;
    overflow-wrap: anywhere;
  }
</style>
