<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sns";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { routeOfArn } from "../lib/arns";
  import Button from "../lib/Button.svelte";
  import { toPoints } from "../lib/chart";
  import { nameOf } from "../lib/format";
  import { firstTime, totalOf } from "../lib/history";
  import Icon from "../lib/Icon.svelte";
  import LineChart from "../lib/LineChart.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import Sparkline from "../lib/Sparkline.svelte";
  import Tile from "../lib/Tile.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import Warning from "../lib/Warning.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import SendDialog from "./SendDialog.svelte";
  import { protocolText } from "./texts";
  import { filterText, routeOfTarget, suspectsIn } from "./topics";

  const { navigation } = usePane();
  let { stage, arn }: { stage: Stage; arn: string } = $props();

  /** Every subscription takes a call, and everybody in the account shares those that AWS allows. */
  const manySubscriptions = 20;
  // The parent creates a new view for every topic.
  // svelte-ignore state_referenced_locally
  const name = nameOf(arn);
  const details = new Polled(
    () => Service.Details(stage.id, arn),
    (d) => ((d?.subscriptions?.length ?? 0) > manySubscriptions ? 300_000 : 60_000),
  );
  const activity = new Polled(
    () => Service.Activity(stage.id, name),
    () => 300_000, // AWS charges for every number
  );
  function refresh() {
    details.refresh();
    activity.refresh();
  }
  untrack(refresh);
  onDestroy(() => {
    details.stop();
    activity.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(details.value);
  const a = $derived(activity.value);
  const subscriptions = $derived(d?.subscriptions ?? []);
  const failed = $derived(totalOf(a?.failed));
  const failedSince = $derived(a && firstTime(a.failed, a.start, a.step));
  const suspects = $derived(suspectsIn(subscriptions));
  const total = (history: (number | null)[] | null | undefined) => (a ? number(totalOf(history)) : "–");

  const begin = $derived(new Date(a?.start ?? 0).getTime());
  const line = (title: string, values: (number | null)[] | null) => ({ name: title, step: a!.step, points: toPoints(values, a!.start, a!.step) });

  let sending = $state(false);
</script>

{#snippet link(text: string, route: Route | undefined)}
  {#if route}<button type="button" class="link" onclick={() => navigation.go(route)}>{text}</button>{:else}{text}{/if}
{/snippet}

<div class="view">
  <ViewHeader {stage} title={name} resource={resourceOf({ stageId: stage.id, view: "topic", topic: arn })}>
    {#snippet actions()}
      {#if d && stage.protection !== Protection.ProtectionReadOnly}<Button onclick={() => (sending = true)}>{t("send.action")}</Button>{/if}
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if d}
    <div class="tiles">
      <Tile label={t("topic.published")} value={total(a?.published)} note={t("topic.period")} error={activity.error}>
        {#if totalOf(a?.published)}<Sparkline values={a!.published!} label={t("topics.history.of", { name })} />{/if}
      </Tile>
      <Tile label={t("topic.delivered")} value={total(a?.delivered)} note={a ? t("topic.filtered", { count: number(totalOf(a.filtered)) }) : ""} hint={t("topic.filtered.note")} error={activity.error} />
      <Tile
        label={t("topic.failed")}
        value={total(a?.failed)}
        note={failedSince === undefined ? "" : t("topic.failed.since", { time: new Date(failedSince).toLocaleTimeString(language, { timeStyle: "short" }) })}
        hint={t("topics.failed.note")}
        error={activity.error}
        bad={failed > 0}
      />
    </div>
    <div class="panel">
      <div class="bar"><strong>{t("topic.deliveries")}</strong><span class="muted">{t("topic.deliveries.note")}</span></div>
      {#if activity.error}
        <Problem error={activity.error} retry={() => activity.refresh()} />
      {:else if a && (totalOf(a.delivered) || failed)}
        <LineChart
          series={[line(t("topic.delivered"), a.delivered), { ...line(t("topic.failed"), a.failed), color: "var(--bad)" }]}
          start={begin}
          end={begin + (a.delivered?.length ?? 0) * a.step * 1000}
          height={130}
          label={t("topic.deliveries.history")}
        />
      {:else}
        <p class="muted">{t(a ? "topic.noNumbers" : "list.loading")}</p>
      {/if}
    </div>
    {#if failed && suspects.length}
      <Warning>
        {t("topic.suspects")}
        {#each suspects as s, i (i)}{#if i}; {/if}<strong>{s.name}</strong>, {t("topic.suspects.messages", { count: number(s.deadLetter!.messages!) })}{/each}.
        {t("topics.failed.note")}
      </Warning>
    {:else if failed}
      <Warning>{t("topic.suspects.unknown")}</Warning>
    {/if}
    <div class="panel">
      <div class="bar"><strong>{t("topic.subscriptions")}</strong>{#if !d.subscriptionsError}<span class="muted">{number(subscriptions.length)}{#if d.more}+{/if}</span>{/if}</div>
      {#if d.subscriptionsError}
        <p class="muted">{t("service.unreadable")}: {d.subscriptionsError}</p>
      {:else if subscriptions.length}
        <table>
          <thead>
            <tr>
              <th>{t("topic.target")}</th>
              <th class="filter">{t("topic.filter")}</th>
              <th class="letters">{t("queue.deadLetter")}</th>
            </tr>
          </thead>
          <tbody>
            {#each subscriptions as s, i (i)}
              <tr>
                <td title={s.endpoint}>
                  {@render link(s.name, routeOfTarget(s, stage))} <span class="muted">{protocolText(s.protocol)}</span>
                  {#if s.pending}<div class="late" title={t("topic.pending.note")}><Icon name="warning" size={12} />{t("topic.pending")}</div>{/if}
                </td>
                {#if s.error}
                  <td colspan="2" class="muted" title={s.error}>{t("service.unreadable")}</td>
                {:else}
                  <td title={s.filterPolicy}>
                    {#if s.pending}<span class="muted">–</span>{:else if s.filterPolicy}<code>{filterText(s.filterPolicy)}</code>{#if s.filterScope === "MessageBody"}&nbsp;<span class="muted">{t("topic.filter.body")}</span>{/if}{:else}<span class="muted">{t("topic.filter.none")}</span>{/if}
                  </td>
                  <td title={s.deadLetter?.error}>
                    {#if s.deadLetter}
                      {@render link(s.deadLetter.name, s.deadLetter.url ? routeOfArn(s.deadLetter.arn, stage) : undefined)}
                      {#if s.deadLetter.messages}<strong class="bad"><Icon name="cross" size={12} />{number(s.deadLetter.messages)}</strong>{:else}<span class="muted">{s.deadLetter.messages === 0 ? t("queues.empty") : t("service.unreadable")}</span>{/if}
                    {:else}
                      <span class="muted">–</span>
                    {/if}
                  </td>
                {/if}
              </tr>
            {/each}
          </tbody>
        </table>
        {#if d.more}<p class="muted">{t("topic.subscriptions.more")}</p>{/if}
      {:else}
        <p class="muted">{t("topic.subscriptions.none")}</p>
      {/if}
    </div>
    <div class="panel">
      <div class="bar"><strong>{t("service.config")}</strong></div>
      <dl>
        <dt>{t("instance.type")}</dt>
        <dd>{d.topic.fifo ? "FIFO" : "Standard"}</dd>
        {#if d.displayName}
          <dt>{t("topic.displayName")}</dt>
          <dd>{d.displayName}</dd>
        {/if}
        <dt>{t("topic.alarms")}</dt>
        <dd title={d.alarmsError}>
          {#each d.alarms ?? [] as alarm (alarm.name)}
            <div>{alarm.name}, <span class={{ bad: alarm.state === "ALARM", muted: alarm.state !== "ALARM" }}>{alarm.state}</span></div>
          {:else}
            <span class="muted">{d.alarmsError ? t("service.unreadable") : "–"}</span>
          {/each}
        </dd>
        <dt>{t("queue.encryption")}</dt>
        <dd>{d.kmsKey ? `KMS, ${d.kmsKey}` : t("queue.encryption.none")}</dd>
      </dl>
    </div>
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>
{#if sending && d}
  <SendDialog {stage} details={d} onsent={() => activity.refresh()} onclose={() => (sending = false)} />
{/if}

<style>
  .view {
    overflow: auto;
  }
  .tiles {
    flex: none;
    display: flex;
    gap: 10px;
  }
  .panel {
    flex: none;
  }
  .panel p {
    padding: 10px 14px;
    overflow-wrap: anywhere;
  }
  .filter {
    width: 36%;
  }
  .letters {
    width: 26%;
  }
  td {
    height: auto;
    padding-top: 6px;
    padding-bottom: 6px;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  code {
    font-size: 12px;
  }
  .late,
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--bad);
    vertical-align: middle;
  }
  .late {
    display: flex;
    color: var(--warn);
    font-weight: 600;
  }
  dl {
    margin: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 5px 14px;
    user-select: text;
    -webkit-user-select: text;
  }
  dt {
    color: var(--muted);
  }
  dd {
    min-width: 0;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .link {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
    text-align: left;
  }
</style>
