<script lang="ts">
  import { Service, type Details, type Value } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { dateTime, nameOf } from "../lib/format";
  import { preferences, t } from "../lib/preferences.svelte";
  import { stages } from "../lib/stages.svelte";
  import Warning from "../lib/Warning.svelte";
  import type { Users } from "../uses/uses";
  import ChangeDialog from "./ChangeDialog.svelte";
  import { recoveryDays } from "./secrets";
  import { accessedText } from "./texts";

  /** Asks before a secret is changed, rotated, deleted or restored. */
  let {
    stage,
    details,
    shown,
    users,
    asking,
    onchange,
    onclose,
  }: {
    stage: Stage;
    details: Details;
    /** The current value, if it is on the screen. */
    shown: Value | undefined;
    /** What uses the secret, as far as it is known. */
    users: Users;
    asking: "change" | "rotate" | "delete" | "restore";
    onchange: () => void;
    onclose: () => void;
  } = $props();

  const id = $props.id();
  const secret = $derived(details.secret);
  const language = $derived(preferences.view.activeLanguage);
  const versionWith = (label: string) => details.versions?.find((v) => v.stages?.includes(label));
  const unfinished = $derived(details.versions?.find((v) => v.unfinished));

  const effects = $derived([
    ...(users.atStart.length ? [t("parameter.change.atStart", { names: users.atStart.join(", ") })] : []),
    ...(users.itself.length ? [t("parameter.change.itself", { names: users.itself.join(", ") })] : []),
  ]);

  const lastAttempt = $derived.by(() => {
    if (unfinished) return t("secret.rotate.unfinished", { time: unfinished.created ? dateTime(new Date(unfinished.created), language) : "–" });
    return secret.rotation.last ? dateTime(new Date(secret.rotation.last), language) : "–";
  });

  let days = $state<number | undefined>(recoveryDays.most);
  const daysAreValid = $derived(days !== undefined && Number.isInteger(days) && days >= recoveryDays.least && days <= recoveryDays.most);
  const end = $derived(daysAreValid ? new Date(stages.now + days! * 86_400_000).toLocaleDateString(language) : "–");
  const usedBy = $derived([...new Set([...users.atStart, ...users.itself])].join(", ") || t("secret.delete.unused"));

  async function rotate(typed: string) {
    await Service.Rotate(stage.id, secret.arn, typed);
    onchange();
  }
  async function remove(typed: string) {
    await Service.Delete(stage.id, secret.arn, typed, days!);
    onchange();
  }
  async function restore(typed: string) {
    await Service.Restore(stage.id, secret.arn, typed);
    onchange();
  }
</script>

{#if asking === "change"}
  <ChangeDialog {stage} {secret} version={versionWith("AWSCURRENT")?.id ?? ""} {shown} {effects} {onchange} {onclose} />
{:else if asking === "rotate"}
  <ConfirmDialog
    {stage}
    title={t("secret.rotate.title", { name: secret.name })}
    resource={secret.name}
    facts={[
      ...(secret.rotation.function ? [{ label: t("kind.function"), value: nameOf(secret.rotation.function) }] : []),
      { label: t("secret.rotate.last"), value: lastAttempt },
    ]}
    note={t("secret.rotate.note")}
    action={t("secret.rotate.confirm")}
    run={rotate}
    {onclose}
  >
    <Warning>{t("secret.rotate.warning")}</Warning>
    {#if unfinished}<Warning>{t("secret.rotate.pending")}</Warning>{/if}
    {#each effects as effect (effect)}<Warning>{effect}</Warning>{/each}
  </ConfirmDialog>
{:else if asking === "delete"}
  <ConfirmDialog
    {stage}
    title={t("parameter.delete.title", { name: secret.name })}
    resource={secret.name}
    facts={[{ label: t("secret.accessed"), value: accessedText(secret.accessed) }, { label: t("uses.title"), value: usedBy }]}
    note={t("secret.delete.note")}
    action={t("secret.delete.confirm")}
    danger
    valid={daysAreValid}
    run={remove}
    {onclose}
  >
    {#snippet children(running)}
      <div class="days">
        <label for="{id}-days">{t("secret.delete.days")}</label>
        <input id="{id}-days" class="control" type="number" min={recoveryDays.least} max={recoveryDays.most} step="1" required disabled={running} bind:value={days} />
        <span>{t("secret.delete.until", { date: end })}</span>
      </div>
      <Warning>{t("secret.delete.warning")}</Warning>
      {#if users.atStart.length}<Warning>{t("parameter.delete.atStart", { names: users.atStart.join(", ") })}</Warning>{/if}
      {#if users.itself.length}<Warning>{t("secret.delete.itself", { names: users.itself.join(", ") })}</Warning>{/if}
      {#if !users.complete}<Warning>{t("parameter.delete.unknown")}</Warning>{/if}
    {/snippet}
  </ConfirmDialog>
{:else}
  <ConfirmDialog {stage} title={t("secret.restore.title", { name: secret.name })} resource={secret.name} facts={[]} note={t("secret.restore.note")} action={t("secret.restore.confirm")} run={restore} {onclose} />
{/if}

<style>
  .days {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
  }
  input {
    width: 64px;
  }
</style>
