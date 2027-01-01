<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind, Service, type Deployment, type Details, type RouteChanges } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { dateTime } from "../lib/format";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Warning from "../lib/Warning.svelte";
  import { isOlder, likelyTarget, routeKey } from "./apis";

  /** Asks before an API stage offers another deployment, and which one. */
  let { stage, details, onchange, onclose }: { stage: Stage; details: Details; onchange: () => void; onclose: () => void } = $props();

  const id = $props.id();
  /** More routes would not fit. */
  const mostRoutes = 5;
  // The view may read the details again while the user decides, and may even choose another stage.
  // Go refuses the change if the stage has another deployment by then.
  // svelte-ignore state_referenced_locally
  const { stage: api, deployment, canary } = details;
  const current = deployment!;
  const language = $derived(preferences.view.activeLanguage);

  const listed = new Loader<Deployment[] | null>();
  const changes = new Loader<RouteChanges>();
  const load = () => listed.load(Service.Deployments(stage.id, api.kind, api.id));
  untrack(load);
  onDestroy(() => {
    listed.cancel();
    changes.cancel();
  });

  const offered = $derived((listed.value ?? []).filter((d) => d.id !== current.id));
  let chosen = $state("");
  const target = $derived(offered.find((d) => d.id === chosen) ?? likelyTarget(offered, current));
  const back = $derived(!target || isOlder(target, current));
  $effect(() => {
    const to = target?.id;
    if (to && api.kind === Kind.REST) untrack(() => changes.load(Service.RouteChanges(stage.id, api.id, current.id, to)));
  });

  const nameOf = (d: Deployment) => [dateTime(new Date(d.created), language), d.description].filter(Boolean).join(", ");
  const known = $derived(api.kind === Kind.REST && changes.value?.known ? changes.value : undefined);
  const removed = $derived(known?.removed ?? []);
  const difference = $derived.by(() => {
    if (api.kind !== Kind.REST) return t("apiDeploy.unknown");
    if (changes.loading) return t("list.loading");
    if (!known) return t("apiDeploy.unknown");
    const parts = [
      { text: "apiDeploy.removed", count: removed.length },
      { text: "apiDeploy.added", count: known.added?.length ?? 0 },
      { text: "apiDeploy.changed", count: known.changed?.length ?? 0 },
    ] as const;
    return parts.filter((p) => p.count).map((p) => t(p.text, { count: number(p.count) })).join(", ") || t("apiDeploy.same");
  });

  async function run(typed: string) {
    await Service.Redeploy(stage.id, { kind: api.kind, api: api.id, stage: api.stage, from: current.id, to: target!.id }, typed);
    onchange();
  }
</script>

<ConfirmDialog
  {stage}
  title={t(back ? "apiDeploy.title.back" : "apiDeploy.title", { name: api.name })}
  resource={api.name}
  facts={[
    { label: t("apis.stage"), value: [api.stage, api.addresses?.[0]].filter(Boolean).join(", ") },
    { label: t("apiDeploy.current"), value: nameOf(current) },
    ...(target ? [{ label: t("apiDeploy.difference"), value: difference }] : []),
  ]}
  note={t("apiDeploy.note")}
  action={t(back ? "apiDeploy.confirm.back" : "apiDeploy.confirm")}
  valid={!!target && !changes.loading}
  {run}
  {onclose}
>
  {#snippet children(running)}
    {#if listed.error}
      <p class="bad" role="alert">{listed.error} <Button onclick={load}>{t("problem.retry")}</Button></p>
    {:else if listed.loading}
      <p class="muted" role="status">{t("list.loading")}</p>
    {:else if !offered.length}
      <p>{t("apiDeploy.none")}</p>
    {:else}
      <div>
        <label for="{id}-target">{t("apiDeploy.target")}</label>
        <select id="{id}-target" class="control" disabled={running} value={target?.id} onchange={(e) => (chosen = e.currentTarget.value)}>
          {#each offered as d (d.id)}<option value={d.id}>{nameOf(d)}</option>{/each}
        </select>
      </div>
      <Warning>
        {t("apiDeploy.warning")}
        {#if removed.length}
          {t("apiDeploy.gone")}
          {removed.slice(0, mostRoutes).map((route) => routeKey(route).replace(" ", "\u00a0")).join(", ")}{#if removed.length > mostRoutes}&nbsp;{t("topics.targets.more", { count: number(removed.length - mostRoutes) })}{/if}.
        {/if}
        {#if changes.error}{t("apiDeploy.unread", { error: changes.error })}{/if}
      </Warning>
      {#if canary}<Warning>{t("apiDeploy.canary", { percent: number(canary) })}</Warning>{/if}
    {/if}
  {/snippet}
</ConfirmDialog>

<style>
  div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 10px;
  }
  select {
    min-width: 0;
    max-width: 100%;
  }
  p {
    overflow-wrap: anywhere;
  }
  .bad {
    color: var(--bad);
  }
</style>
