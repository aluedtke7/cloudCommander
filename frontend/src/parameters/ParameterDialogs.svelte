<script lang="ts">
  import { Service, type Parameter, type Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import Warning from "../lib/Warning.svelte";
  import { breaksJson, withLineBreaksOf } from "./edit";
  import type { Users } from "../uses/uses";

  /** Asks before a parameter is changed or deleted. */
  let {
    stage,
    parameter,
    value,
    users,
    asking,
    onchange,
    ondelete,
    onclose,
  }: {
    stage: Stage;
    parameter: Parameter;
    /** The current value, unless it is secret and hidden. */
    value: string | undefined;
    /** What uses the parameter, as far as it is known. */
    users: Users;
    /** What the user wants to do. A version is to be restored. */
    asking: "change" | "delete" | { version: Version; value: string | undefined };
    onchange: () => void;
    ondelete: () => void;
    onclose: () => void;
  } = $props();

  const id = $props.id();
  const { name } = $derived(parameter);
  // What the user has seen when the dialog opened. The view behind it may load a newer version.
  // svelte-ignore state_referenced_locally
  const seen = parameter.number;
  // svelte-ignore state_referenced_locally
  const old = value;
  let edited = $state(old ?? "");
  const next = $derived(withLineBreaksOf(old ?? "", edited));

  const mostText = 200;
  /** Names a version with its value, but does not keep a secret one on the screen. */
  function versionText(n: number, text: string | undefined): string {
    const version = t("parameter.version.of", { number: number(n) });
    if (text === undefined || parameter.secret) return version;
    return `${text.length > mostText ? `${text.slice(0, mostText)} …` : text} (${version})`;
  }
  const before = { label: t("parameter.before"), value: versionText(seen, old) };
  const effects = $derived([
    ...(users.atStart.length ? [t("parameter.change.atStart", { names: users.atStart.join(", ") })] : []),
    ...(users.itself.length ? [t("parameter.change.itself", { names: users.itself.join(", ") })] : []),
  ]);

  async function change(typed: string) {
    await Service.SetValue(stage.id, name, typed, seen, next);
    onchange();
  }
  async function restore(typed: string, version: number) {
    await Service.Restore(stage.id, name, typed, seen, version);
    onchange();
  }
  async function remove(typed: string) {
    await Service.Delete(stage.id, name, typed);
    ondelete();
  }
</script>

{#if asking === "change"}
  <ConfirmDialog
    {stage}
    title={t("parameter.change.title", { name })}
    resource={name}
    facts={[before]}
    note={t("parameter.change.note", { number: number(seen) })}
    action={t("parameter.change.confirm")}
    valid={edited !== "" && next !== old}
    run={change}
    {onclose}
  >
    {#snippet children(running)}
      <label for="{id}-value">{t("parameter.new")} <span class="muted">{parameter.type}</span></label>
      <textarea id="{id}-value" rows={Math.min(12, Math.max(3, edited.split("\n").length))} spellcheck="false" autocapitalize="off" autocomplete="off" disabled={running} bind:value={edited}></textarea>
      {#if old !== undefined && breaksJson(old, edited)}<Warning>{t("parameter.change.json")}</Warning>{/if}
      {#each effects as effect (effect)}<Warning>{effect}</Warning>{/each}
    {/snippet}
  </ConfirmDialog>
{:else if asking === "delete"}
  <ConfirmDialog {stage} title={t("parameter.delete.title", { name })} resource={name} facts={[before]} note={t("parameter.delete.note")} action={t("parameter.delete.confirm")} danger run={remove} {onclose}>
    <Warning>{t("parameter.delete.warning")}</Warning>
    {#if users.atStart.length}<Warning>{t("parameter.delete.atStart", { names: users.atStart.join(", ") })}</Warning>{/if}
    {#if users.itself.length}<Warning>{t("parameter.delete.itself", { names: users.itself.join(", ") })}</Warning>{/if}
    {#if !users.complete}<Warning>{t("parameter.delete.unknown")}</Warning>{/if}
  </ConfirmDialog>
{:else}
  {const { version, value: restored } = $derived(asking)}
  <ConfirmDialog
    {stage}
    title={t("parameter.restore.title", { name, number: number(version.number) })}
    resource={name}
    facts={[before, { label: t("parameter.after"), value: versionText(version.number, restored) }]}
    note={t("parameter.restore.note")}
    action={t("parameter.restore.confirm")}
    run={(typed) => restore(typed, version.number)}
    {onclose}
  >
    {#each effects as effect (effect)}<Warning>{effect}</Warning>{/each}
  </ConfirmDialog>
{/if}

<style>
  label {
    margin-bottom: -6px;
  }
  textarea {
    max-height: 40vh;
    padding: 8px 10px;
    resize: vertical;
    border: 1px solid var(--line);
    border-radius: min(var(--radius), 8px);
    background: var(--field);
    color: var(--text);
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.5;
  }
</style>
