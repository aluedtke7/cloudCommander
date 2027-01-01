<script lang="ts">
  import { untrack } from "svelte";
  import { Role, Service, type Details, type NodeNumbers } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/elasticache";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { decimal } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import Warning from "../lib/Warning.svelte";
  import type { Users } from "../uses/uses";
  import { engineText, replicatedShards, shardsText } from "./caches";

  /** Asks before the primary of a shard fails on purpose. */
  let {
    stage,
    details,
    numbersOf,
    users,
    onchange,
    onclose,
  }: {
    stage: Stage;
    details: Details;
    /** What is known about a node. */
    numbersOf: (cluster: string, id: string) => NodeNumbers | undefined;
    /** What uses the cache, as far as it is known. */
    users: Users | undefined;
    onchange: () => void;
    onclose: () => void;
  } = $props();

  const id = $props.id();
  const cache = $derived(details.cache);
  const shards = $derived(replicatedShards(details));
  let shard = $state(untrack(() => replicatedShards(details)[0]?.id ?? ""));

  const nodes = $derived((cache.nodes ?? []).filter((node) => node.shard === shard).map((node) => ({ ...node, lag: numbersOf(node.cluster, node.id)?.lag, role: node.role || numbersOf(node.cluster, node.id)?.role })));
  const primary = $derived(nodes.find((node) => node.role === Role.RolePrimary));
  const replicas = $derived(nodes.filter((node) => node.role === Role.RoleReplica));
  const lagText = (lag: number | null | undefined) => (lag == null ? "" : `, ${t("cache.failover.lag", { lag: decimal(lag) })}`);
  const usedBy = $derived(users && [...new Set([...users.atStart, ...users.itself])].join(", "));

  async function run(typed: string) {
    await Service.TestFailover(stage.id, cache.name, shard, typed);
    onchange();
  }
</script>

<ConfirmDialog
  {stage}
  title={t("cache.failover.title", { name: cache.name })}
  resource={cache.name}
  facts={[
    { label: "Cache", value: `${engineText(cache)}, ${shardsText(cache.shards)}` },
    { label: t("cache.failover.primary"), value: primary ? t("cache.failover.node", { name: primary.cluster, zone: primary.zone || "–" }) : t("database.reboot.users.unknown") },
    { label: t(replicas.length > 1 ? "cache.failover.candidates" : "cache.failover.next"), value: replicas.map((node) => node.cluster + lagText(node.lag)).join("; ") || t("database.reboot.users.unknown") },
    { label: t("uses.title"), value: usedBy || t(users?.complete ? "database.reboot.unused" : "database.reboot.users.unknown") },
  ]}
  note={t("cache.failover.note")}
  action={t("cache.failover.confirm")}
  danger
  valid={shards.some((s) => s.id === shard)}
  {run}
  {onclose}
>
  {#snippet children(running)}
    {#if shards.length > 1}
      <label for="{id}-shard">{t("cache.failover.shard")}</label>
      <select id="{id}-shard" class="control" disabled={running} bind:value={shard}>
        {#each shards as s (s.id)}<option value={s.id}>{s.slots ? t("cache.shard.slots", { id: s.id, slots: s.slots }) : s.id}</option>{/each}
      </select>
    {/if}
    <Warning>{t("cache.failover.warning", { shard })}</Warning>
  {/snippet}
</ConfirmDialog>

<style>
  label {
    margin-bottom: -6px;
  }
</style>
