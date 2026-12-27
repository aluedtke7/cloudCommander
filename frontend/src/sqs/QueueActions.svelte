<script lang="ts">
  import { MoveStatus, Service, type Details } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import Warning from "../lib/Warning.svelte";
  import type { HeldMessages } from "./heldMessages.svelte";
  import { consumersOf, isMoving } from "./queues";
  import SendDialog from "./SendDialog.svelte";

  /** What the user can do with a queue. Messages can only move back from a dead-letter queue. */
  let { stage, details, held, onchange }: { stage: Stage; details: Details; held: HeldMessages; onchange: () => void } = $props();

  const queue = $derived(details.queue);
  const name = $derived(queue.name);
  const sources = $derived(details.queue.sources ?? []);
  const total = $derived(queue.ready + queue.inFlight + queue.delayed);
  const scope = $derived({ label: t("queue.scope"), value: t("queue.scope.all", { count: number(total) }) });
  let asking = $state<"send" | "purge" | "redrive" | "stop">();

  /** Messages per second. SQS allows 500 at most, 0 leaves it to SQS. */
  const speeds = [0, 1, 10, 100];
  let speed = $state(0);
  /** Functions that begin at once with what comes back. */
  const consumer = $derived(consumersOf(details.sources ?? []).find((c) => !c.disabled)?.name);
  const most = $derived(details.sources?.find((s) => s.deadLetter)?.deadLetter?.maxReceives);

  async function purge(typed: string) {
    await Service.Purge(stage.id, queue.url, typed);
    held.clear();
    onchange();
  }

  async function redrive(typed: string) {
    await held.release(); // SQS only moves messages that nobody has reserved. If this fails, some would stay behind.
    await Service.Redrive(stage.id, queue.url, typed, speed);
    held.clear();
    onchange();
  }

  async function stop(typed: string) {
    await Service.StopRedrive(stage.id, queue.url, typed);
    onchange();
  }

  const close = () => (asking = undefined);
</script>

{#if stage.protection !== Protection.ProtectionReadOnly}
  {#if !sources.length}<Button onclick={() => (asking = "send")}>{t("send.action")}</Button>{/if}
  <Button danger onclick={() => (asking = "purge")}>{t("purge.action")}</Button>
  {#if sources.length}
    {#if isMoving(details.move)}
      <Button disabled={details.move?.status !== MoveStatus.MoveRunning} onclick={() => (asking = "stop")}>{t("moveBack.stop.action")}</Button>
    {:else}
      <Button primary onclick={() => (asking = "redrive")}><Icon name="swap" />{t("moveBack.action")}</Button>
    {/if}
  {/if}
{/if}

{#if asking === "send"}
  <SendDialog {stage} {queue} onsent={onchange} onclose={close} />
{:else if asking === "purge"}
  <ConfirmDialog {stage} title={t("purge.title", { name })} resource={name} facts={[scope]} note={t("purge.note")} action={t("purge.confirm")} danger run={purge} onclose={close}>
    <Warning>{t("purge.warning")}</Warning>
  </ConfirmDialog>
{:else if asking === "redrive"}
  <ConfirmDialog
    {stage}
    title={t("moveBack.title", { name })}
    resource={name}
    facts={[scope, { label: t("moveBack.target"), value: sources.map((s) => s.name).join(", ") }]}
    note={t("moveBack.note")}
    action={t("moveBack.confirm")}
    run={redrive}
    onclose={close}
  >
    {#snippet children(running)}
      <label>
        {t("moveBack.speed")}
        <select class="control" disabled={running} bind:value={speed}>
          {#each speeds as s (s)}<option value={s}>{s ? t("moveBack.speed.limit", { count: number(s) }) : t("moveBack.speed.fast")}</option>{/each}
        </select>
      </label>
      <Warning>{consumer ? t("moveBack.warning", { name: consumer, count: String(most ?? "?") }) : t("moveBack.warning.unknown")}</Warning>
    {/snippet}
  </ConfirmDialog>
{:else if asking === "stop"}
  <ConfirmDialog {stage} title={t("moveBack.stop.title", { name })} resource={name} facts={[]} note={t("moveBack.stop.note")} action={t("moveBack.stop.confirm")} run={stop} onclose={close} />
{/if}

<style>
  label {
    display: flex;
    align-items: center;
    gap: 14px;
    color: var(--muted);
  }
  select {
    color: var(--text);
  }
</style>
