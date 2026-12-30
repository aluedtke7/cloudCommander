<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Secret, type Value } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { t } from "../lib/preferences.svelte";
  import Warning from "../lib/Warning.svelte";
  import { breaksJson, withLineBreaksOf } from "../parameters/edit";
  import { fieldsOf, withFields } from "./secrets";

  /** Asks for the new value of a secret. What was confidential stays hidden, unless the user wants to edit it as text. */
  let {
    stage,
    secret,
    version,
    shown,
    effects,
    onchange,
    onclose,
  }: {
    stage: Stage;
    secret: Secret;
    /** The ID of the current version, or empty if there is none. */
    version: string;
    /** The current value, if the user has it on the screen already. */
    shown: Value | undefined;
    /** What the change means for those that use the secret. */
    effects: string[];
    onchange: () => void;
    onclose: () => void;
  } = $props();

  const id = $props.id();
  // What the user has seen when the dialog opened. The view behind it may load a newer version.
  const [seen, visible] = untrack(() => [version, shown]);
  // Only the old value tells which fields there are.
  const reading = new Loader<Value>();
  if (seen && !visible) untrack(() => reading.load(Service.Reveal(stage.id, secret.arn, seen)));
  onDestroy(() => reading.cancel());

  const old = $derived(visible ?? reading.value);
  const fields = $derived(old && !old.binary ? fieldsOf(old.text) : undefined);
  /** The new values by the name of their field. Those that stay as they are are missing. */
  let edited = $state.raw<Record<string, string>>({});
  /** The whole value, if the user edits it as text. */
  let text = $state(untrack(() => (visible && !visible.binary && !fieldsOf(visible.text) ? visible.text : undefined)));

  const changed = $derived(fields && old ? withFields(old.text, edited) : undefined);
  const next = $derived(fields && text === undefined ? changed : withLineBreaksOf(old?.text ?? "", text ?? ""));
  const valid = $derived(!reading.loading && !old?.binary && !!next && next !== old?.text);

  function edit(name: string, value: string) {
    edited = { ...edited, [name]: value };
  }
  function keep(name: string) {
    const { [name]: _, ...others } = edited;
    edited = others;
  }
  const rowsOf = (value: string) => Math.min(8, value.split("\n").length);

  async function run(typed: string) {
    await Service.SetValue(stage.id, secret.arn, typed, seen, next!);
    onchange();
  }
</script>

<ConfirmDialog
  {stage}
  title={t("parameter.change.title", { name: secret.name })}
  resource={secret.name}
  facts={[]}
  note={t("secret.change.note")}
  action={t("parameter.change.confirm")}
  {valid}
  {run}
  {onclose}
>
  {#snippet children(running)}
    {#if reading.loading}
      <p class="muted" role="status">{t("secret.change.reading")}</p>
    {:else if old?.binary}
      <Warning>{t("secret.change.binary")}</Warning>
    {:else if fields && text === undefined}
      <div class="fields">
        {#each fields as { name, value, harmless }, i (name)}
          {const current = $derived(edited[name])}
          <label for="{id}-{i}" title={name}>{name}</label>
          {#if harmless || current !== undefined}
            <textarea
              id="{id}-{i}"
              rows={rowsOf(current ?? value)}
              placeholder={harmless ? undefined : t("parameter.new")}
              spellcheck="false"
              autocapitalize="off"
              autocomplete="off"
              disabled={running}
              value={current ?? value}
              oninput={(e) => edit(name, e.currentTarget.value)}
            ></textarea>
          {:else}
            <span id="{id}-{i}" class="muted" aria-label={t("parameter.hidden")}>••••••••</span>
          {/if}
          {#if current !== undefined}
            <button type="button" class="link" disabled={running} aria-label={t("secret.change.keep.field", { name })} onclick={() => keep(name)}>{t("secret.change.keep")}</button>
          {:else if !harmless}
            <button type="button" class="link" disabled={running} aria-label={t("secret.change.replace.field", { name })} onclick={() => edit(name, "")}>{t("secret.change.replace")}</button>
          {:else}
            <span></span>
          {/if}
        {/each}
      </div>
      {#if changed === undefined}<Warning>{t("secret.change.invalid")}</Warning>{/if}
      <div><Button disabled={running || changed === undefined} title={t("secret.change.text.note")} onclick={() => (text = changed)}>{t("secret.change.text")}</Button></div>
    {:else}
      {#if reading.error}<Warning>{t("secret.change.unreadable", { error: reading.error })}</Warning>{/if}
      <label class="whole" for="{id}-value">{t("parameter.new")}</label>
      <textarea id="{id}-value" rows={Math.min(12, Math.max(3, (text ?? "").split("\n").length))} spellcheck="false" autocapitalize="off" autocomplete="off" disabled={running} bind:value={() => text ?? "", (value) => (text = value)}></textarea>
      {#if old && text && breaksJson(old.text, text)}<Warning>{t("parameter.change.json")}</Warning>{/if}
    {/if}
    {#each effects as effect (effect)}<Warning>{effect}</Warning>{/each}
  {/snippet}
</ConfirmDialog>

<style>
  .fields {
    max-height: 40vh;
    overflow: auto;
    display: grid;
    grid-template-columns: minmax(0, auto) minmax(0, 1fr) auto;
    align-items: center;
    gap: 6px 12px;
  }
  .fields label {
    overflow-wrap: anywhere;
    font-weight: 600;
  }
  .whole {
    margin-bottom: -6px;
  }
  textarea {
    max-height: 40vh;
    padding: 6px 10px;
    resize: vertical;
    border: 1px solid var(--line);
    border-radius: min(var(--radius), 8px);
    background: var(--field);
    color: var(--text);
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.5;
  }
  .link {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
  }
</style>
