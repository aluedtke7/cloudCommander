<script lang="ts">
  import { Presence } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { ExecutionStatus } from "../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types";
  import Button from "../lib/Button.svelte";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import PeriodChip from "../lib/PeriodChip.svelte";
  import PeriodForm from "../lib/PeriodForm.svelte";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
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
  /** Whether the user is choosing a period by hand. */
  let choosing = $state(false);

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
  <PeriodChip range={list.filter} bind:choosing onchange={(range) => list.setFilter(range)} />
  {@render presence("tasks", t("filter.tasks"))}
  {@render presence("subs", t("subs.column"), t("subs.note"))}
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
<PeriodForm range={list.filter} bind:choosing onchange={(range) => list.setFilter(range)} />
