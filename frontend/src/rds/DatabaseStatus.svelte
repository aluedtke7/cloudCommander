<script lang="ts">
  import type { Database } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/rds";
  import Icon from "../lib/Icon.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import { isBusy, isStopped, statusText } from "./databases";

  /** Shows the status of a database, and when AWS starts a stopped one again. */
  let { database }: { database: Database } = $props();

  const tone = $derived(database.status === "available" ? "ok" : isStopped(database) ? "idle" : isBusy(database) ? "run" : "bad");
  const icons = { ok: "ok", idle: "stop", run: "refresh", bad: "cross" } as const;
  const restarts = $derived(database.restarts && isStopped(database) ? new Date(database.restarts).toLocaleDateString(preferences.view.activeLanguage, { day: "numeric", month: "short" }) : "");
</script>

<span class={tone} title={restarts ? t("databases.restarts.note") : database.status}><Icon name={icons[tone]} size={12} />{statusText(database.status)}{#if restarts}&nbsp;<small>{t("databases.restarts", { date: restarts })}</small>{/if}</span>

<style>
  span {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-weight: 600;
    vertical-align: middle;
  }
  small {
    color: var(--muted);
    font-weight: 400;
  }
  .ok {
    color: var(--ok);
  }
  .bad {
    color: var(--bad);
  }
  .run {
    color: var(--accent);
  }
  .idle {
    color: var(--muted);
  }
</style>
