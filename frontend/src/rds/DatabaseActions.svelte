<script lang="ts">
  import { Service, type Details } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/rds";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import Warning from "../lib/Warning.svelte";
  import type { Users } from "../uses/uses";
  import { canReboot, engineText, isAurora, isReady, isSnapshotName, snapshotName } from "./databases";
  import { changes } from "./changes.svelte";

  /** Lets the user save a database in a snapshot, and restart it. */
  let {
    stage,
    details,
    connections,
    usersOf,
    onsnapshot,
    onchange,
  }: {
    stage: Stage;
    details: Details;
    /** How many are open, if that is known. */
    connections: number | undefined;
    /** Returns what uses the database, as far as it is known. */
    usersOf: () => Users | undefined;
    /** Gets the name of a new snapshot. */
    onsnapshot: (name: string) => void;
    onchange: () => void;
  } = $props();

  const id = $props.id();
  const database = $derived(details.database);
  const ready = $derived(isReady(database));
  let asking = $state.raw<"snapshot" | "reboot">();
  /** What is known when the dialog opens. */
  let users = $state.raw<Users>();
  let snapshot = $state("");
  let failover = $state(false);

  const most = $derived(database.isCluster ? 63 : 255);
  const engine = $derived({ label: t("kind.database"), value: details.standby ? `${engineText(database)}, Multi-AZ` : engineText(database) });
  const usedBy = $derived(users && [...new Set([...users.atStart, ...users.itself])].join(", "));

  function ask(what: "snapshot" | "reboot") {
    snapshot = snapshotName(database.name, new Date(), most);
    failover = false;
    users = usersOf();
    asking = what;
  }

  async function save(typed: string) {
    const name = snapshot;
    await Service.CreateSnapshot(stage.id, database.arn, typed, name);
    onsnapshot(name);
    changed();
  }
  async function reboot(typed: string) {
    await Service.Reboot(stage.id, database.arn, typed, failover);
    changed();
  }
  function changed() {
    changes.add();
    onchange();
  }
</script>

{#if stage.protection !== Protection.ProtectionReadOnly}
  {#if !database.cluster}<Button disabled={!ready} title={ready ? undefined : t("database.action.later")} onclick={() => ask("snapshot")}>{t("database.snapshot")}</Button>{/if}
  {#if canReboot(database)}<Button danger disabled={!ready} title={ready ? undefined : t("database.action.later")} onclick={() => ask("reboot")}>{t("database.reboot")}</Button>{/if}
{/if}

{#if asking === "snapshot"}
  <ConfirmDialog
    {stage}
    title={t("database.snapshot.title", { name: database.name })}
    resource={database.name}
    facts={[engine]}
    note={t("database.snapshot.note")}
    action={t("database.snapshot.confirm")}
    valid={isSnapshotName(snapshot, most)}
    run={save}
    onclose={() => (asking = undefined)}
  >
    {#snippet children(running)}
      <label for="{id}-name">{t("database.snapshot.name")}</label>
      <input id="{id}-name" class="control" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" maxlength={most} aria-describedby="{id}-rule" aria-invalid={!isSnapshotName(snapshot, most)} disabled={running} bind:value={snapshot} />
      <small id="{id}-rule" class={{ bad: !isSnapshotName(snapshot, most) }}>{t("database.snapshot.rule", { most: number(most) })}</small>
      {#if !details.standby && !isAurora(database)}<Warning>{t("database.snapshot.pause")}</Warning>{/if}
    {/snippet}
  </ConfirmDialog>
{:else if asking === "reboot"}
  <ConfirmDialog
    {stage}
    title={t("database.reboot.title", { name: database.name })}
    resource={database.name}
    facts={[
      engine,
      ...(database.cluster ? [{ label: t("database.cluster"), value: `${database.cluster}${details.clusterError ? "" : `, ${t(database.writer ? "databases.writer" : "databases.reader")}`}` }] : []),
      { label: t("databases.connections"), value: connections === undefined ? t("database.reboot.connections.unknown") : t("database.reboot.connections", { count: number(Math.round(connections)) }) },
      { label: t("uses.title"), value: usedBy || t(users?.complete ? "database.reboot.unused" : "database.reboot.users.unknown") },
    ]}
    note={t(failover ? "database.reboot.note.failover" : "database.reboot.note")}
    action={t("database.reboot.confirm")}
    danger
    run={reboot}
    onclose={() => (asking = undefined)}
  >
    {#snippet children(running)}
      {#if details.standby && !database.cluster}
        <label class="failover"><input type="checkbox" disabled={running} bind:checked={failover} />{t("database.reboot.failover")}</label>
      {/if}
      {#if usedBy && !users?.complete}<Warning>{t("database.reboot.users.missing")}</Warning>{/if}
    {/snippet}
  </ConfirmDialog>
{/if}

<style>
  label {
    margin-bottom: -6px;
  }
  .failover {
    margin-bottom: 0;
    display: flex;
    align-items: center;
    gap: 8px;
  }
  small {
    margin-top: -6px;
    color: var(--muted);
  }
  .bad {
    color: var(--bad);
  }
</style>
