<script lang="ts">
  import { Presence } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { ExecutionStatus } from "../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types";
  import Button from "../lib/Button.svelte";
  import { localInput } from "../lib/format";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { period } from "./filter";
  import type { ExecutionList } from "./list.svelte";

  /** What the list shows. It must have read its filter before. */
  let { list }: { list: ExecutionList } = $props();

  const statuses = [
    ExecutionStatus.ExecutionStatusRunning,
    ExecutionStatus.ExecutionStatusSucceeded,
    ExecutionStatus.ExecutionStatusFailed,
    ExecutionStatus.ExecutionStatusTimedOut,
    ExecutionStatus.ExecutionStatusAborted,
  ];
  const day = 24;
  const ranges = [1, 3, 6, 12, day, 2 * day, 3 * day, 7 * day, 14 * day, 30 * day, 60 * day, 90 * day];

  function rangeText(hours: number): string {
    if (hours === 1) return t("filter.hour");
    if (hours <= day) return t("filter.hours", { count: String(hours) });
    return t("filter.days", { count: String(hours / day) });
  }

  /** The period the user is choosing, as values of the inputs. */
  // svelte-ignore state_referenced_locally
  let draft = $state(list.filter.from ? currentPeriod() : undefined);
  const valid = $derived(!!draft && new Date(draft.from) <= new Date(draft.to));

  function chooseRange(value: string) {
    if (value !== "custom") {
      draft = undefined;
      list.setFilter({ hours: Number(value), from: null, to: null });
      return;
    }
    draft = currentPeriod();
  }

  /** What the list shows at the moment. */
  function currentPeriod() {
    const { since, until = Date.now() } = period(list.filter, Date.now());
    return { from: localInput(new Date(since)), to: localInput(new Date(until)) };
  }

  function applyRange() {
    if (!draft || !valid) return;
    list.setFilter({ from: new Date(draft.from).toISOString(), to: new Date(draft.to).toISOString() });
  }

  const chosen = $derived(list.filter.statuses ?? []);
  const statusText = $derived(chosen.length ? chosen.map((s) => t(`status.${s}` as Key)).join(", ") : t("filter.all"));

  function toggle(status: ExecutionStatus) {
    list.setFilter({ statuses: chosen.includes(status) ? chosen.filter((s) => s !== status) : [...chosen, status] });
  }
</script>

{#snippet presence(kind: "tasks" | "subs", label: string, note = "")}
  <label class={["chip", { on: list.filter[kind] !== Presence.PresenceAny }]} title={note}>
    {label}
    <select value={list.filter[kind]} onchange={(e) => list.setFilter({ [kind]: e.currentTarget.value as Presence })}>
      {#each [Presence.PresenceAny, Presence.PresenceWith, Presence.PresenceWithout] as choice (choice)}
        <option value={choice}>{t(`filter.presence.${choice}` as Key)}</option>
      {/each}
    </select>
  </label>
{/snippet}

<div class="bar">
  <details class={["chip", { on: chosen.length }]}>
    <summary>{t("filter.status")} <strong>{statusText}</strong><Icon name="down" size={11} /></summary>
    <div class="menu">
      {#each statuses as status (status)}
        <label>
          <input type="checkbox" checked={chosen.includes(status)} onchange={() => toggle(status)} />
          <StatusLabel {status} />
        </label>
      {/each}
      <Button disabled={!chosen.length} onclick={() => list.setFilter({ statuses: [] })}>{t("filter.showAll")}</Button>
    </div>
  </details>
  <label class="chip on">
    {t("filter.range")}
    <select value={draft ? "custom" : String(list.filter.hours)} onchange={(e) => chooseRange(e.currentTarget.value)}>
      {#each ranges as hours (hours)}<option value={String(hours)}>{rangeText(hours)}</option>{/each}
      <option value="custom">{t("filter.custom")}</option>
    </select>
  </label>
  {@render presence("tasks", t("filter.tasks"))}
  {@render presence("subs", t("subs.column"), t("subs.note"))}
  <span class="muted" title={t("filter.kept.note")}><Icon name="pin" size={12} />{t("filter.kept")}</span>
  <input
    class="control search"
    type="search"
    autocorrect="off"
    spellcheck="false"
    aria-label={t("filter.search")}
    placeholder={t("filter.search")}
    value={list.filter.search}
    oninput={(e) => list.search(e.currentTarget.value)}
  />
</div>
{#if draft}
  <form
    class="bar"
    onsubmit={(e) => {
      e.preventDefault();
      applyRange();
    }}
  >
    <label>{t("filter.from")} <input class="control" type="datetime-local" bind:value={draft.from} /></label>
    <label>{t("filter.to")} <input class="control" type="datetime-local" bind:value={draft.to} /></label>
    <Button type="submit" primary disabled={!valid}>{t("filter.apply")}</Button>
    {#if !valid}<span class="invalid">{t("filter.invalid")}</span>{/if}
  </form>
{/if}

<style>
  .muted {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .invalid {
    color: var(--bad);
  }
</style>
