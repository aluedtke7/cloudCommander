<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service as Lambda } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
  import type { Consumer } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/consumers";
  import { MoveStatus, Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, nameOf } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { toPoints } from "../lib/chart";
  import LineChart from "../lib/LineChart.svelte";
  import { number } from "../lib/localized";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import Sparkline from "../lib/Sparkline.svelte";
  import Tile from "../lib/Tile.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { changes } from "./changes.svelte";
  import { HeldMessages } from "./heldMessages.svelte";
  import Messages from "./Messages.svelte";
  import QueueActions from "./QueueActions.svelte";
  import { ageOf, consumersOf, isBehind, isMoving, span } from "./queues";

  const { navigation } = usePane();
  let { stage, url }: { stage: Stage; url: string } = $props();

  // The parent creates a new view for every queue.
  // svelte-ignore state_referenced_locally
  const name = nameOf(url);
  // svelte-ignore state_referenced_locally
  const held = new HeldMessages(stage.id, url);
  const details = new Polled(
    () => Service.Details(stage.id, url),
    (d) => changes.pause(isMoving(d?.move)),
  );
  const activity = new Polled(
    () => Service.Activity(stage.id, name, deadLetter ?? ""),
    () => 300_000, // AWS charges for every number
  );
  const failures = new Polled(
    () => Lambda.Numbers(stage.id, suspectNames.split(","), { hours: 24, from: null, to: null }),
    () => 300_000,
  );
  untrack(() => details.refresh());
  onDestroy(() => {
    details.stop();
    activity.stop();
    failures.stop();
    held.close();
  });

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(details.value);
  const q = $derived(d?.queue);
  const deadLetter = $derived(d && (d.queue.deadLetter?.name ?? ""));
  $effect(() => {
    if (deadLetter !== undefined) untrack(() => activity.refresh());
  });
  const isDeadLetter = $derived(!!q?.sources?.length);
  const age = $derived(q && ageOf(q, activity.value));
  const highestAge = $derived(Math.max(0, ...(activity.value?.ages ?? []).map((a) => a ?? 0)));

  /** The functions that may be why messages end up in this dead-letter queue. */
  const suspects = $derived(consumersOf(d?.sources ?? []));
  const suspectNames = $derived(suspects.map((c) => c.name).join());
  $effect(() => {
    if (suspectNames) untrack(() => failures.refresh());
  });

  const begin = $derived(new Date(activity.value?.start ?? 0).getTime());
  const line = (name: string, values: (number | null)[] | null) => ({ name, step: activity.value!.step, points: toPoints(values, activity.value!.start, activity.value!.step) });
  const has = (values: (number | null)[] | null | undefined) => !!values?.some((v) => v !== null);

  function refresh() {
    details.refresh();
    if (deadLetter !== undefined) activity.refresh();
    if (suspectNames) failures.refresh();
  }
  function changed() {
    changes.add();
    details.refresh();
  }
</script>

{#snippet queueLink(to: { url: string; name: string })}
  <button type="button" class="link" onclick={() => navigation.go({ stageId: stage.id, view: "queue", queue: to.url })}>{to.name}</button>
{/snippet}
{#snippet functionLink({ arn, name }: Consumer)}
  <button type="button" class="link" onclick={() => navigation.go({ stageId: stage.id, view: "function", function: arn })}>{name}</button>
{/snippet}

<div class="view">
  <ViewHeader {stage} title={name} resource={resourceOf({ stageId: stage.id, view: "queue", queue: url })}>
    {#snippet actions()}
      {#if d}<QueueActions {stage} details={d} {held} onchange={changed} />{/if}
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if d && q}
    {#if d.move && isMoving(d.move)}
      <p class="move" role="status">
        <Icon name="swap" size={14} />
        {t(d.move.status === MoveStatus.MoveCancelling ? "moveBack.stopping" : "moveBack.running", { count: number(d.move.moved), total: d.move.total === null ? "?" : number(d.move.total) })}
      </p>
    {/if}
    <div class="tiles">
      <Tile label={t("queue.ready")} value={number(q.ready)} note={t("queue.inFlight.count", { count: number(q.inFlight) })} hint={t("queue.approximate")} bad={isDeadLetter && q.ready > 0}>
        {#if has(activity.value?.ready)}<Sparkline values={activity.value!.ready!} label={t("queues.history.of", { name })} bad={isDeadLetter && q.ready > 0} />{/if}
      </Tile>
      <Tile
        label={t("queue.oldest")}
        value={age === undefined ? "–" : span(age, language)}
        note={highestAge ? t("queue.oldest.most", { time: span(highestAge, language) }) : ""}
        hint={isBehind(q, activity.value) ? t("queues.late") : undefined}
        error={activity.error}
      >
        {#if has(activity.value?.ages)}<Sparkline values={activity.value!.ages!} label={t("queue.oldest.history")} />{/if}
      </Tile>
      {#if q.deadLetter}
        <Tile label={t("queue.inDeadLetter")} value={d.deadLetter ? number(d.deadLetter.ready) : "–"} note={q.deadLetter.name} error={d.deadLetterError} bad={!!d.deadLetter?.ready}>
          {#if d.deadLetter?.ready && has(activity.value?.deadLetters)}<Sparkline values={activity.value!.deadLetters!} label={t("queues.history.of", { name: q.deadLetter.name })} bad />{/if}
        </Tile>
      {/if}
    </div>
    {#if !isDeadLetter}
      <div class="panel throughput">
        <div class="bar"><strong>{t("queue.throughput")}</strong><span class="muted">{t("queue.throughput.note")}</span></div>
        {#if activity.error}
          <Problem error={activity.error} retry={() => activity.refresh()} />
        {:else if has(activity.value?.sent) || has(activity.value?.deleted)}
          <LineChart
            series={[line(t("queue.sent"), activity.value!.sent), line(t("queue.deleted"), activity.value!.deleted)]}
            start={begin}
            end={begin + (activity.value!.sent?.length ?? 0) * activity.value!.step * 1000}
            height={130}
            label={t("queue.throughput.history")}
          />
        {:else}
          <p class="muted">{t(activity.value ? "queue.noNumbers" : "list.loading")}</p>
        {/if}
      </div>
    {/if}
    {#if isDeadLetter}
      <dl class="panel origin">
        <dt>{t("queues.deadLetterOf")}</dt>
        <dd>
          {#each d.queue.sources ?? [] as source (source.url)}
            {const most = $derived(d.sources?.find((s) => s.url === source.url)?.deadLetter?.maxReceives)}
            <div>{@render queueLink(source)}{#if most}, {t("queue.after", { count: number(most) })}{/if}</div>
          {/each}
        </dd>
        {#if suspects.length}
          <dt>{t("queue.suspects")}</dt>
          <dd>
            {#each suspects as suspect (suspect.arn)}
              {const errors = $derived(failures.value?.[suspect.name]?.errors)}
              <div title={failures.error}>{@render functionLink(suspect)}{#if errors !== undefined}: {t("queue.suspects.errors", { count: number(errors) })}{/if}</div>
            {/each}
          </dd>
        {/if}
        {#if d.move && !isMoving(d.move)}
          <dt>{t("moveBack.last")}</dt>
          <dd title={d.move.reason}>
            {dateTime(new Date(d.move.started), language)}, {t(`moveBack.status.${d.move.status as "COMPLETED"}`, { count: number(d.move.moved) })}
          </dd>
        {:else if d.moveError}
          <dt>{t("moveBack.last")}</dt>
          <dd class="muted" title={d.moveError}>{t("service.unreadable")}</dd>
        {/if}
      </dl>
    {/if}
    <Messages {stage} queue={q} {held} onreceive={() => details.refresh()} ondelete={changed} />
    <div class="panel config">
      <div class="bar"><strong>{t("service.config")}</strong></div>
      <dl class="scroll">
        {#if d.sourcesError}
          <dt>{t("queues.deadLetterOf")}</dt>
          <dd class="muted" title={d.sourcesError}>{t("service.unreadable")}</dd>
        {/if}
        <dt title={t("queue.consumers.note")}>{t("queue.consumers")}</dt>
        <dd title={d.consumersError || t("queue.consumers.note")}>
          {#each q.consumers ?? [] as c (c.arn)}
            <div>{@render functionLink(c)}, {t("queue.batch", { count: number(c.batchSize) })}{#if c.disabled}&nbsp;<span class="muted">({t("function.trigger.disabled")})</span>{/if}</div>
          {:else}
            <span class="muted">{d.consumersError ? t("service.unreadable") : "–"}</span>
          {/each}
        </dd>
        {#if !isDeadLetter || q.deadLetter}
          <dt>{t("queue.deadLetter")}</dt>
          <dd>{#if q.deadLetter}{@render queueLink(q.deadLetter)}, {t("queue.after", { count: number(q.deadLetter.maxReceives) })}{:else}{t("queue.deadLetter.none")}{/if}</dd>
        {/if}
        <dt>{t("instance.type")}</dt>
        <dd>{q.fifo ? "FIFO" : "Standard"}</dd>
        <dt>{t("queue.hidden")}</dt>
        <dd>{t("queue.hidden.after", { time: span(q.hidden, language) })}</dd>
        <dt>{t("queue.retention")}</dt>
        <dd>{span(q.retention, language)}</dd>
        <dt>{t("queue.delay")}</dt>
        <dd>{q.delay ? span(q.delay, language) : t("queue.delay.none")}</dd>
        <dt>{t("queue.encryption")}</dt>
        <dd>{q.kmsKey ? `KMS, ${q.kmsKey}` : q.encrypted ? "SSE-SQS" : t("queue.encryption.none")}</dd>
        {#if q.created}
          <dt>{t("queue.created")}</dt>
          <dd>{dateTime(new Date(q.created), language)}</dd>
        {/if}
      </dl>
    </div>
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    overflow: auto;
  }
  .move {
    flex: none;
    padding: 9px 12px;
    display: flex;
    align-items: center;
    gap: 9px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--selected);
  }
  .tiles {
    flex: none;
    display: flex;
    gap: 10px;
  }
  .throughput,
  .origin,
  .config {
    flex: none;
  }
  .throughput p {
    padding: 10px 14px;
  }
  dl {
    margin: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: auto 1fr;
    align-content: start;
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
