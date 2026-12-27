<script lang="ts">
  import { Service, type Details } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ec2";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import Icon from "../lib/Icon.svelte";
  import { t } from "../lib/preferences.svelte";
  import { changes } from "./changes.svelte";
  import { confirmationOf, shortId, stopWarnings } from "./instances";

  /** What the user can do with an instance, depending on its state. */
  let { stage, details, onchange }: { stage: Stage; details: Details; onchange: () => void } = $props();

  const instance = $derived(details.instance);
  const name = $derived(confirmationOf(instance));
  const facts = $derived([
    { label: t("instance.label"), value: `${shortId(instance.id)}, ${instance.type}` },
    ...(instance.group ? [{ label: t("instance.group"), value: instance.group }] : []),
  ]);
  type Action = "start" | "stop" | "reboot";
  let asking = $state<Action>();

  const calls = { start: Service.Start, stop: Service.Stop, reboot: Service.Reboot };
  async function run(action: Action, typed: string) {
    await calls[action](stage.id, instance.id, typed);
    changes.add();
    onchange();
  }
</script>

{#if stage.protection !== Protection.ProtectionReadOnly}
  {#if instance.state === "running"}
    <Button onclick={() => (asking = "reboot")}>{t("reboot.action")}</Button>
    <Button danger onclick={() => (asking = "stop")}>{t("halt.action")}</Button>
  {:else if instance.state === "stopped"}
    <Button primary onclick={() => (asking = "start")}>{t("boot.action")}</Button>
  {/if}
{/if}

{#if asking === "start"}
  <ConfirmDialog {stage} title={t("boot.title", { name })} resource={name} {facts} note={t("boot.note")} action={t("boot.confirm")} run={(typed) => run("start", typed)} onclose={() => (asking = undefined)} />
{:else if asking === "reboot"}
  <ConfirmDialog {stage} title={t("reboot.title", { name })} resource={name} {facts} note={t("reboot.note")} action={t("reboot.confirm")} danger run={(typed) => run("reboot", typed)} onclose={() => (asking = undefined)} />
{:else if asking === "stop"}
  <ConfirmDialog {stage} title={t("halt.title", { name })} resource={name} {facts} note={t(instance.group ? "halt.note.group" : "halt.note")} action={t("halt.confirm")} danger run={(typed) => run("stop", typed)} onclose={() => (asking = undefined)}>
    {#snippet children()}
      {#each stopWarnings(details) as warning (warning)}
        <p class="warn"><Icon name="warning" size={14} /><span>{t(warning, { group: instance.group })}</span></p>
      {/each}
    {/snippet}
  </ConfirmDialog>
{/if}

<style>
  .warn {
    padding: 9px 12px;
    display: flex;
    gap: 9px;
    border: 1px solid var(--warn);
    border-radius: min(var(--radius), 8px);
    background: var(--warn-bg);
    overflow-wrap: anywhere;
  }
  .warn :global(svg) {
    margin-top: 2px;
    color: var(--warn);
  }
</style>
