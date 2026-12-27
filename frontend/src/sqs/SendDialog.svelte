<script lang="ts">
  import { Service, type Attribute, type Queue } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import Icon from "../lib/Icon.svelte";
  import JsonInput from "../lib/JsonInput.svelte";
  import { t } from "../lib/preferences.svelte";

  /** Asks for a message and sends it. */
  let { stage, queue, onsent, onclose }: { stage: Stage; queue: Queue; onsent: () => void; onclose: () => void } = $props();

  const id = $props.id();
  let body = $state("");
  let group = $state("");
  /** Unlike crypto.randomUUID, this also works on pages with a scheme of their own, as on macOS. */
  const newId = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");
  // Without an ID, SQS would refuse the message, unless the queue takes it from the content.
  // svelte-ignore state_referenced_locally
  let deduplication = $state(queue.contentDeduplication ? "" : newId());
  let attributes = $state<Attribute[]>([]);

  /** The most that SQS allows. */
  const mostAttributes = 10;
  const filled = $derived(attributes.filter((a) => a.name || a.value));
  const valid = $derived(
    !!body &&
      (!queue.fifo || (!!group && (queue.contentDeduplication || !!deduplication))) &&
      filled.every((a) => a.name && a.value) &&
      new Set(filled.map((a) => a.name)).size === filled.length,
  );
  const consumer = $derived(queue.consumers?.find((c) => !c.disabled)?.name);

  async function run(typed: string) {
    await Service.Send(stage.id, queue.url, typed, { body, group, deduplication: queue.fifo ? deduplication : "", attributes: filled });
    onsent();
  }
</script>

<ConfirmDialog
  {stage}
  title={t("send.title", { name: queue.name })}
  resource={queue.name}
  facts={[]}
  note={consumer ? t("send.note", { name: consumer }) : t("send.note.unknown")}
  action={t("send.confirm")}
  {valid}
  {run}
  {onclose}
>
  {#snippet children(running)}
    <JsonInput label={t("message.body")} text disabled={running} bind:value={body} />
    {#if queue.fifo}
      <div class="pair">
        <label for="{id}-group">{t("message.group")}<input id="{id}-group" class="control" autocomplete="off" spellcheck="false" disabled={running} bind:value={group} /></label>
        <label for="{id}-dedup">
          {t("message.deduplication")}
          <input id="{id}-dedup" class="control" autocomplete="off" spellcheck="false" disabled={running} placeholder={queue.contentDeduplication ? t("message.deduplication.content") : ""} bind:value={deduplication} />
        </label>
      </div>
    {/if}
    {#each attributes as attribute, i (i)}
      <div class="pair">
        <label for="{id}-name-{i}">{t("message.attribute")}<input id="{id}-name-{i}" class="control" autocomplete="off" spellcheck="false" disabled={running} bind:value={attribute.name} /></label>
        <label for="{id}-value-{i}">{t("message.value")}<input id="{id}-value-{i}" class="control" autocomplete="off" spellcheck="false" disabled={running} bind:value={attribute.value} /></label>
      </div>
    {/each}
    {#if attributes.length < mostAttributes}
      <button type="button" class="add" disabled={running} onclick={() => attributes.push({ name: "", value: "" })}><Icon name="plus" size={13} />{t("message.attribute.add")}</button>
    {/if}
  {/snippet}
</ConfirmDialog>

<style>
  .pair {
    display: flex;
    gap: 10px;
  }
  label {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .add {
    align-self: flex-start;
    padding: 0;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
  }
</style>
