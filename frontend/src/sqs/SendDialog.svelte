<script lang="ts">
  import { untrack } from "svelte";
  import { Service, type Queue } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { MessageDraft } from "../lib/messageDraft.svelte";
  import MessageFields from "../lib/MessageFields.svelte";
  import { t } from "../lib/preferences.svelte";

  /** Asks for a message and sends it. */
  let { stage, queue, onsent, onclose }: { stage: Stage; queue: Queue; onsent: () => void; onclose: () => void } = $props();

  const draft = untrack(() => new MessageDraft(queue.fifo, queue.contentDeduplication));
  const consumer = $derived(queue.consumers?.find((c) => !c.disabled)?.name);

  async function run(typed: string) {
    const { body, group, deduplication, filled } = draft;
    await Service.Send(stage.id, queue.url, typed, { body, group, deduplication, attributes: filled.map(({ name, value }) => ({ name, value })) });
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
  valid={draft.valid}
  {run}
  {onclose}
>
  {#snippet children(running)}<MessageFields {draft} disabled={running} />{/snippet}
</ConfirmDialog>
