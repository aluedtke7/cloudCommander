<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Answer, Service, type AttributeType, type Details, type Draft, type Recipient } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sns";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import { MessageDraft } from "../lib/messageDraft.svelte";
  import MessageFields from "../lib/MessageFields.svelte";
  import { t } from "../lib/preferences.svelte";
  import { reasonText } from "./texts";

  /** Asks for a message, shows who would get it, and sends it. */
  let { stage, details, onsent, onclose }: { stage: Stage; details: Details; onsent: () => void; onclose: () => void } = $props();

  const { name, arn } = $derived(details.topic);
  const draft = untrack(() => new MessageDraft(details.topic.fifo, details.contentDeduplication));
  const message = $derived<Draft>({
    body: draft.body,
    group: draft.group,
    deduplication: draft.deduplication,
    attributes: draft.filled.map((a) => ({ ...a, type: a.type as AttributeType })),
  });

  const subscriptions = $derived(details.subscriptions ?? []);
  const recipients = new Loader<Recipient[] | null>();
  $effect(() => {
    recipients.load(Service.Recipients(subscriptions, message), true);
  });
  onDestroy(() => recipients.cancel());
  /** The view behind may have loaded other subscriptions since the answer. */
  const answers = $derived(recipients.value?.length === subscriptions.length ? recipients.value : undefined);
  const count = $derived(answers?.filter((r) => r.answer === Answer.Yes).length ?? 0);
  const unsure = $derived(answers?.filter((r) => r.answer === Answer.Unsure).length ?? 0);

  const icons = { [Answer.Yes]: "ok", [Answer.No]: "cross", [Answer.Unsure]: "dashed" } as const;

  async function run(typed: string) {
    await Service.Send(stage.id, arn, typed, message);
    onsent();
  }
</script>

<ConfirmDialog {stage} title={t("send.title", { name })} resource={name} facts={[]} note={t("publish.note")} action={t("send.confirm")} valid={draft.valid} {run} {onclose}>
  {#snippet children(running)}
    <MessageFields {draft} typed disabled={running} />
    {#if details.subscriptionsError}
      <p class="muted">{t("publish.unreadable", { error: details.subscriptionsError })}</p>
    {:else if !subscriptions.length}
      <p class="muted">{t("topic.subscriptions.none")}</p>
    {:else if recipients.error}
      <p class="muted">{t("publish.unreadable", { error: recipients.error })}</p>
    {:else if answers}
      <div class="recipients">
        <strong role="status">{t("publish.recipients", { count: number(count), total: number(subscriptions.length) })}{#if unsure}, {t("publish.unsure", { count: number(unsure) })}{/if}</strong>
        <ul>
          {#each subscriptions as s, i (i)}
            {const r = $derived(answers[i]!)}
            <li class={r.answer} title={s.endpoint}>
              <Icon name={icons[r.answer as Answer.Yes]} size={12} /><span class="name">{s.name}</span>{#if r.reason}<span class="muted">{reasonText(r)}</span>{/if}
            </li>
          {/each}
        </ul>
        {#if details.more}<span class="muted">{t("topic.subscriptions.more")}</span>{/if}
      </div>
    {/if}
  {/snippet}
</ConfirmDialog>

<style>
  p {
    overflow-wrap: anywhere;
  }
  .recipients {
    padding: 9px 12px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    border: 1px solid var(--line);
    border-radius: min(var(--radius), 8px);
    background: var(--panel);
  }
  ul {
    max-height: 22vh;
    margin: 0;
    padding: 0;
    overflow: auto;
    list-style: none;
  }
  li {
    padding: 2px 0;
    display: flex;
    align-items: baseline;
    gap: 7px;
  }
  li :global(svg) {
    align-self: center;
    color: var(--muted);
  }
  .yes :global(svg) {
    color: var(--ok);
  }
  .name {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .no .name {
    color: var(--muted);
  }
</style>
