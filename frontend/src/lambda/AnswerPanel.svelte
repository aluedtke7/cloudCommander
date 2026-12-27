<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { milliseconds } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { lasted, number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { compare } from "../stepfunctions/compare";
  import { isJson, readJson } from "../stepfunctions/json";
  import JsonRows from "../stepfunctions/JsonRows.svelte";
  import AnswerLog from "./AnswerLog.svelte";
  import type { FunctionCall } from "./calls.svelte";

  /** What a function has answered to an invocation by the user, and its log. */
  let {
    stage,
    call,
    onlog,
    onretry,
  }: {
    stage: Stage;
    call: FunctionCall;
    /** The log has arrived. */
    onlog: () => void;
    /** The user wants to invoke the function again. */
    onretry: () => void;
  } = $props();

  /** An answer has up to 6 MB. More characters at once make the window slow. */
  const maxShown = 200_000;

  const answer = $derived(call.answer);
  const status = $derived(call.running ? "running" : !answer || answer.failed ? "invocation.failed" : "succeeded");
  const payload = $derived(answer?.payload ?? "");
  const rows = $derived(payload.length <= maxShown && isJson(payload) ? compare(readJson(payload)).rows : undefined);
  const language = $derived(preferences.view.activeLanguage);
  const facts = $derived.by(() => {
    const report = answer?.report;
    if (!report) return "";
    return [
      milliseconds(report.duration, language),
      ...(report.init ? [`${t("invocations.init")} ${milliseconds(report.init, language)}`] : []),
      `${number(report.memoryUsed)} MB`,
    ].join(" · ");
  });

  let copied = $state("");
  async function copy() {
    await Clipboard.SetText(payload);
    copied = answer!.requestId;
  }
</script>

<div class="panel">
  <div class="bar">
    <strong>{t("invoke.answer")}</strong>
    {#if answer?.requestId}<code title={answer.requestId}>{answer.requestId.slice(0, 8)}</code>{/if}
    <StatusLabel {status} />
    <span class="muted facts">{call.running ? lasted({ started: call.started!.toISOString(), stopped: null }) : facts}</span>
    {#if answer}<Button onclick={copy}>{t(copied === answer.requestId ? "data.copied" : "data.copy")}</Button>{/if}
    {#if !call.running}<Button onclick={() => call.close()} aria-label={t("invoke.close")} title={t("invoke.close")}><Icon name="cross" /></Button>{/if}
  </div>
  {#if call.running}
    <p role="status">{t("invoke.running")}</p>
  {:else if call.error}
    <Problem title={t("invoke.failed")} error={call.error} retry={onretry} />
    <p>{t("invoke.uncertain")}</p>
  {:else if answer}
    <div class="parts">
      <div class="scroll">
        {#if rows}
          <JsonRows {rows} />
        {:else}
          {#if payload.length > maxShown}<p>{t("invoke.shortened")}</p>{/if}
          <pre>{payload.slice(0, maxShown)}</pre>
        {/if}
      </div>
      {#if answer.requestId}<div class="log"><AnswerLog {stage} name={call.name} {answer} {onlog} /></div>{/if}
    </div>
  {/if}
</div>

<style>
  .panel {
    flex: 1;
    min-width: 0;
  }
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  .facts {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .parts {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  .scroll {
    flex: 1;
    min-width: 0;
    padding: 8px 0;
  }
  .log {
    flex: 1.6;
    min-width: 0;
    display: flex;
    flex-direction: column;
    border-left: 1px solid var(--line);
  }
  pre {
    margin: 0;
    padding: 0 14px;
    font-family: var(--mono);
    font-size: 12px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  p {
    padding: 14px;
    color: var(--muted);
    text-align: center;
  }
  /* Next to the list, there is no room for both side by side. */
  @container (width < 760px) {
    .parts {
      flex-direction: column;
    }
    .scroll {
      flex: 1 0 150px;
    }
    .log {
      flex: 2 1 0;
      min-height: 0;
      border-top: 1px solid var(--line);
      border-left: 0;
    }
  }
</style>
