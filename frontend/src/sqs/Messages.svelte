<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import type { Queue } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { dateTime, errorText } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, neighbour, rowKeys } from "../lib/rowKeys.svelte";
  import Warning from "../lib/Warning.svelte";
  import { compare } from "../stepfunctions/compare";
  import { isJson, readJson } from "../stepfunctions/json";
  import JsonRows from "../stepfunctions/JsonRows.svelte";
  import type { HeldMessage, HeldMessages } from "./heldMessages.svelte";
  import { span } from "./queues";

  /** The messages the user has received, and what is in the chosen one. */
  let { stage, queue, held, onreceive, ondelete }: { stage: Stage; queue: Queue; held: HeldMessages; onreceive: () => void; ondelete: () => void } = $props();

  const language = $derived(preferences.view.activeLanguage);
  const readOnly = $derived(stage.protection === Protection.ProtectionReadOnly);
  const isDeadLetter = $derived(!!queue.sources?.length);
  const total = $derived(queue.ready + queue.inFlight);
  const consumer = $derived(queue.consumers?.find((c) => !c.disabled)?.name);

  let selected = $state("");
  const chosen = $derived(held.all.find((m) => m.id === selected));
  /** JSON that is longer makes the window slow. */
  const maxShown = 200_000;
  const rows = $derived(chosen && chosen.body.length <= maxShown && isJson(chosen.body) ? compare(readJson(chosen.body)).rows : undefined);
  /** The whole body in the list would make it slow. */
  const begin = (body: string) => body.slice(0, 200).replace(/\s+/g, " ");
  const shortId = (id: string) => (id.length > 12 ? `${id.slice(0, 4)}…${id.slice(-4)}` : id);
  const sentAt = ({ sent }: HeldMessage) => (sent ? dateTime(new Date(sent), language, true) : "–");

  function step(direction: 1 | -1) {
    const next = neighbour(held.all, chosen, direction);
    if (next) selected = next.id;
  }

  async function receive() {
    await held.receive(isDeadLetter);
    onreceive();
  }

  /** Why the last message could not be released. */
  let releaseError = $state("");
  async function release(message: HeldMessage) {
    releaseError = "";
    try {
      await held.release([message]);
    } catch (e) {
      releaseError = errorText(e);
    }
    onreceive();
  }

  let copied = $state("");
  async function copy({ id, body }: HeldMessage) {
    await Clipboard.SetText(body);
    copied = id;
  }

  /** Those the user is asked about. They stay the same while the dialog is open. */
  let deleting = $state.raw<HeldMessage[]>();
  async function remove(typed: string) {
    try {
      await held.delete(deleting!, typed, t("messages.expired.note"));
    } finally {
      ondelete(); // some may be gone even if others are not
    }
  }
</script>

<div class={["panel", "messages", { filled: held.all.length }]}>
  <div class="bar">
    <strong>{t("messages.title")}</strong>
    {#if held.all.length}<span class="muted">{t("messages.received", { count: number(held.all.length), total: number(Math.max(total, held.all.length)) })}</span>{/if}
    <span class="end"></span>
    {#if held.ticked.length}
      <Button danger disabled={!held.deletable.length} title={held.deletable.length ? undefined : t("messages.expired.note")} onclick={() => (deleting = held.deletable)}>
        {t("messages.delete.action", { count: number(held.deletable.length) })}
      </Button>
    {/if}
    {#if !readOnly}
      <Button disabled={held.loading} onclick={receive}>{t(held.loading ? "messages.receiving" : held.all.length ? "messages.more" : "messages.receive")}</Button>
    {/if}
  </div>
  {#if held.error}<Problem error={held.error} title={t("messages.failed")} retry={receive} />{/if}
  {#if held.all.length}
    <div class="scroll" {@attach rowKeys(`messages|${stage.id}|${queue.url}`, step)}>
      <table>
        <thead>
          <tr>
            <th class="tick"></th>
            <th class="sent">{t("messages.sent")}</th>
            <th class="number receives" title={t("messages.receives.note")}>{t("messages.receives")}</th>
            <th class="id">{t("messages.id")}</th>
            <th>{t("message.body")}</th>
          </tr>
        </thead>
        <tbody>
          {#each held.all as m (m.id)}
            <tr class={{ selected: m.id === selected }} onclick={() => (selected = selected === m.id ? "" : m.id)} {@attach m.id === selected && follow}>
              <td>{#if !readOnly}<input type="checkbox" aria-label={t("messages.tick", { id: shortId(m.id) })} checked={held.ticked.includes(m.id)} onclick={(e) => e.stopPropagation()} onchange={() => held.toggle(m.id)} />{/if}</td>
              <td><button type="button" aria-pressed={m.id === selected}>{sentAt(m)}</button></td>
              <td class="number">{number(m.receives)}</td>
              <td title={m.id}><code>{shortId(m.id)}</code></td>
              <td><code>{begin(m.body)}</code></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
  {#if held.exhausted}<p role="status">{t(held.all.length ? "messages.noMore" : "messages.none")}</p>{/if}
  {#if !held.all.length && !held.exhausted}
    <p>
      {#if readOnly}
        {t("messages.readOnly")}
      {:else if isDeadLetter}
        {t("messages.note.deadLetter")}
      {:else}
        {consumer ? t("messages.note.consumer", { name: consumer }) : t("messages.note")}
        {#if queue.fifo}{t("messages.note.fifo")}{/if}
        {#if queue.deadLetter}{t("messages.note.moves", { count: number(queue.deadLetter.maxReceives) })}{/if}
      {/if}
    </p>
  {/if}
</div>

{#if chosen}
  <div class="panel body">
    <div class="bar">
      <strong>{t("message.body")}</strong>
      <code title={chosen.id}>{shortId(chosen.id)}</code>
      <span class="end"></span>
      {#if held.isReserved(chosen)}
        <span class="muted" title={t("messages.reserved.note")}>{t("messages.reserved", { time: span(Math.ceil((chosen.until - held.now) / 1000), language) })}</span>
        <Button onclick={() => release(chosen!)}>{t("messages.release")}</Button>
      {:else}
        <span class="muted" title={t("messages.expired.note")}>{t("messages.expired")}</span>
      {/if}
      <Button onclick={() => copy(chosen!)}>{t(copied === chosen.id ? "data.copied" : "messages.copy")}</Button>
      <Button onclick={() => (selected = "")} aria-label={t("messages.close")} title={t("messages.close")}><Icon name="cross" /></Button>
    </div>
    {#if releaseError}<p class="bad" role="alert">{releaseError}</p>{/if}
    {#if chosen.group || chosen.attributes?.length}
      <dl>
        {#if chosen.group}
          <dt>{t("message.group")}</dt>
          <dd>{chosen.group}</dd>
        {/if}
        {#each chosen.attributes ?? [] as { name, value } (name)}
          <dt>{name}</dt>
          <dd>{value}</dd>
        {/each}
      </dl>
    {/if}
    <div class="scroll">
      {#if rows}<JsonRows {rows} />{:else}<pre>{chosen.body}</pre>{/if}
    </div>
  </div>
{/if}

{#if deleting}
  <ConfirmDialog
    {stage}
    title={t(deleting.length === 1 ? "messages.delete.title.one" : "messages.delete.title", { count: number(deleting.length), name: queue.name })}
    resource={queue.name}
    facts={[{ label: t("messages.title"), value: deleting.map((m) => shortId(m.id)).join(", ") }]}
    note={t("messages.delete.note")}
    action={t("messages.delete.confirm")}
    danger
    run={remove}
    onclose={() => (deleting = undefined)}
  >
    <Warning>{t("messages.delete.warning")}</Warning>
  </ConfirmDialog>
{/if}

<style>
  .messages {
    flex: none;
  }
  .messages.filled {
    flex: 1.4 1 0;
    min-height: 300px;
  }
  .body {
    flex: 1 1 0;
    min-height: 240px;
  }
  .panel > p {
    padding: 10px 14px;
  }
  .bad {
    color: var(--bad);
    overflow-wrap: anywhere;
  }
  .end {
    flex: 1;
  }
  .tick {
    width: 24px;
  }
  .sent {
    width: 116px;
  }
  .receives {
    width: 68px;
  }
  .id {
    width: 88px;
  }
  .number {
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  input {
    margin: 0;
    vertical-align: middle;
  }
  tr.selected {
    background: var(--selected);
  }
  code,
  pre {
    font-family: var(--mono);
    font-size: 12px;
  }
  pre {
    margin: 0;
    padding: 10px 14px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  dl {
    flex: none;
    max-height: 90px;
    margin: 0;
    padding: 8px 14px;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 3px 14px;
    overflow: auto;
    border-bottom: 1px solid var(--line);
    user-select: text;
    -webkit-user-select: text;
  }
  dt {
    color: var(--muted);
  }
  dd {
    min-width: 0;
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
