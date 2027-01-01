<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Kind, Service, TargetKind, type Details, type Route as ApiRoute, type StageName, type Target } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { routeOfArn } from "../lib/arns";
  import Button from "../lib/Button.svelte";
  import { toPoints } from "../lib/chart";
  import { dateTime, milliseconds } from "../lib/format";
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
  import { share } from "../lambda/functions";
  import RedeployDialog from "./RedeployDialog.svelte";
  import { authorizationsOf, isPreflight, kindName, routeKey, sortRows } from "./apis";

  const { navigation } = usePane();
  /** Without apiStage, the view shows the most likely one. */
  let { stage, api, kind, name, apiStage = "" }: { stage: Stage; api: string; kind: string; name: string; apiStage?: string } = $props();

  // The parent creates a new view for every API and each of its stages.
  const details = new Polled(
    () => Service.Details(stage.id, kind as Kind, api, apiStage),
    () => 300_000, // everybody in the account shares the calls that AWS allows
  );
  const activity = new Polled(
    () => Service.Activity(stage.id, stageName!),
    () => 300_000, // AWS charges for every number
  );
  const routeNumbers = new Polled(
    () => {
      const [asked, of] = [measured, shownStage];
      return Service.RouteNumbers(stage.id, stageName!, asked.map(({ method, path }) => ({ method, path }))).then((found) => ({ of, byRoute: new Map(asked.map((r, i) => [routeKey(r), found?.[i]])) }));
    },
    () => 300_000,
  );
  untrack(() => details.refresh());
  onDestroy(() => {
    details.stop();
    activity.stop();
    routeNumbers.stop();
  });

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(details.value);
  const a = $derived(activity.value);
  const shownStage = $derived(d?.stage.stage ?? "");
  const stageName = $derived<StageName | undefined>(d && shownStage ? { id: d.stage.id, name: d.stage.name, kind: d.stage.kind, stage: shownStage } : undefined);
  const routes = $derived(d?.routes ?? []);
  const measured = $derived(routes.filter((r) => r.metrics && !isPreflight(r)));
  const measuredKeys = $derived(measured.map(routeKey).join());
  $effect(() => {
    if (shownStage) untrack(() => activity.refresh());
  });
  $effect(() => {
    if (shownStage && measuredKeys) untrack(() => routeNumbers.refresh());
  });

  function refresh() {
    details.refresh();
    if (stageName) activity.refresh();
    if (measured.length) routeNumbers.refresh();
  }

  // Without apiStage, a refresh may choose another one.
  const byRoute = $derived(routeNumbers.value?.of === shownStage ? routeNumbers.value.byRoute : undefined);
  const rows = $derived(sortRows(routes.filter((r) => !isPreflight(r)).map((route) => ({ route, numbers: byRoute?.get(routeKey(route)) }))));
  const preflights = $derived(routes.filter(isPreflight).length);
  const authorizations = $derived(authorizationsOf(rows.map((r) => r.route)));
  const isSocket = $derived(kind === Kind.WebSocket);

  const calls = $derived(totalOf(a?.calls));
  const failed = $derived(totalOf(a?.serverErrors));
  const failedSince = $derived(a && firstTime(a.serverErrors, a.start, a.step));
  const failedNote = $derived(
    failedSince === undefined ? "" : `${share(failed, calls, language)}, ${t("topic.failed.since", { time: new Date(failedSince).toLocaleTimeString(language, { timeStyle: "short" }) })}`,
  );
  const begin = $derived(new Date(a?.start ?? 0).getTime());
  const line = (title: string, values: (number | null)[] | null) => ({ name: title, step: a!.step, points: toPoints(values, a!.start, a!.step) });
  const time = (value: number | null | undefined) => (value == null ? "–" : milliseconds(value, language));

  /** The log group of the calls, if it is in this stage. */
  const logGroup = $derived(d?.accessLog?.group && d.accessLog.arn.startsWith(`arn:aws:logs:${stage.region}:${stage.accountId}:`) ? d.accessLog.group : "");

  /** What the user saw when they asked for another deployment. The dialog stays whatever a refresh brings. */
  let redeploying = $state.raw<Details>();

  function show(next: string) {
    navigation.go({ stageId: stage.id, view: "api", api, kind, name, apiStage: next });
  }

  function targetText({ kind: type, name: target }: Target): string {
    if (type === TargetKind.TargetMock) return t("api.target.mock");
    if (target) return target;
    return { [TargetKind.TargetStepFunctions]: "Step Functions", [TargetKind.TargetSQS]: "SQS" }[type as string] ?? t("api.target.unknown");
  }

  function authorizationText({ authorization, authorizer }: Pick<ApiRoute, "authorization" | "authorizer">): string {
    const names: Record<string, string> = { NONE: t("api.auth.none"), AWS_IAM: "IAM", CUSTOM: "Lambda", JWT: "JWT", COGNITO_USER_POOLS: "Cognito" };
    const type = names[authorization] ?? authorization;
    return authorizer ? `${authorizer} (${type})` : type;
  }
</script>

{#snippet link(text: string, route: Route | undefined)}
  {#if route}<button type="button" class="link" onclick={() => navigation.go(route)}>{text}</button>{:else}{text}{/if}
{/snippet}

<div class="view">
  <ViewHeader {stage} title={name} resource={resourceOf({ stageId: stage.id, view: "api", api, kind, name })}>
    {#if d && (d.stages?.length ?? 0) > 1}
      <select class="control" aria-label={t("apis.stage")} title={t("apis.stage.note")} value={shownStage} onchange={(e) => show(e.currentTarget.value)}>
        {#each d.stages ?? [] as other (other)}<option value={other}>{other}</option>{/each}
      </select>
    {:else if shownStage}
      <span class="muted" title={t("apis.stage.note")}>{shownStage}</span>
    {/if}
    {#snippet actions()}
      {#if d?.accessLog?.readable}<Button onclick={() => navigation.go({ stageId: stage.id, view: "apiRequests", api, kind, name, apiStage: shownStage })}><Icon name="lines" />{t("requests.open")}</Button>{/if}
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if d && !shownStage}
    <p class="muted">{t("api.noStages")}</p>
  {:else if d}
    <div class="tiles">
      <Tile label={t(isSocket ? "api.messages" : "apis.calls")} value={a ? number(calls) : "–"} note={t("topic.period")} error={activity.error}>
        {#if calls}<Sparkline values={a!.calls!} label={t("apis.history.of", { name })} />{/if}
      </Tile>
      <Tile label={t("api.errors")} value={a ? number(failed) : "–"} note={failedNote} hint={isSocket ? t("api.errors.socket") : undefined} error={activity.error} bad={failed > 0}>
        {#if failed}<Sparkline values={a!.serverErrors!} label={t("api.errors.history")} bad />{/if}
      </Tile>
      <Tile label={t(isSocket ? "api.p95.target" : "api.p95")} value={time(a?.p95)} note={t("topic.period")} hint={t("apis.p95.note")} error={activity.error}>
        {#if a?.p95 != null}<Sparkline values={a.p95History!} label={t("api.p95.history")} />{/if}
      </Tile>
    </div>
    {#if d.stage.sharedNumbers}<Warning>{t("apis.shared")}</Warning>{/if}
    <div class="panel">
      <div class="bar"><strong>{t("api.failures")}</strong><span class="muted">{t("topic.deliveries.note")}</span></div>
      {#if activity.error}
        <Problem error={activity.error} retry={() => activity.refresh()} />
      {:else if a && (failed || totalOf(a.clientErrors))}
        <LineChart
          series={[{ ...line("5xx", a.serverErrors), color: "var(--bad)" }, line("4xx", a.clientErrors)]}
          start={begin}
          end={begin + (a.calls?.length ?? 0) * a.step * 1000}
          height={130}
          label={t("api.failures.history")}
        />
      {:else}
        <p class="muted">{t(a ? "api.failures.none" : "list.loading")}</p>
      {/if}
    </div>
    <div class="panel">
      <div class="bar">
        <strong>{t("api.routes")}</strong><span class="muted">{number(rows.length)}{#if preflights}, {t("api.routes.preflight", { count: number(preflights) })}{/if}</span>
      </div>
      {#if d.routesError}<p class="muted">{t("api.routes.incomplete")}: {d.routesError}</p>{/if}
      {#if routeNumbers.error}<Problem error={routeNumbers.error} title={t("queues.numbers.failed")} retry={() => routeNumbers.refresh()} />{/if}
      {#if rows.length}
        <table>
          <thead>
            <tr>
              <th>{t("api.route")}</th>
              <th class="target">{t("topic.target")}</th>
              {#if measured.length}
                <th class="number sum" title={t("queues.history")}>{t("apis.calls")}</th>
                <th class="number errors" title={t("queues.history")}>5xx</th>
                <th class="number latency" title={t("apis.p95.note")}>p95</th>
              {/if}
            </tr>
          </thead>
          <tbody>
            {#each rows as { route, numbers: n } (routeKey(route))}
              <tr>
                <td title={authorizationText(route)}>{#if route.method}<strong>{route.method}</strong>{" "}{/if}{route.path}</td>
                <td title={route.target?.arn || route.target?.url}>
                  {#if route.target}{@render link(targetText(route.target), routeOfArn(route.target.arn, stage))}{:else}<span class="muted">{t("api.target.unknown")}</span>{/if}
                </td>
                {#if measured.length}
                  {const missing = $derived(route.metrics && routeNumbers.loading && !n ? "…" : "–")}
                  <td class="number">{n?.calls == null ? missing : number(n.calls)}</td>
                  <td class="number">{#if n?.serverErrors}<strong class="bad"><Icon name="cross" size={12} />{number(n.serverErrors)}</strong>{:else}{n?.serverErrors ?? missing}{/if}</td>
                  <td class="number">{n?.p95 == null ? missing : time(n.p95)}</td>
                {/if}
              </tr>
            {/each}
          </tbody>
        </table>
      {:else if !d.routesError}
        <p class="muted">{t("api.routes.none")}</p>
      {/if}
      {#if rows.length && !measured.length}<p class="muted">{t(isSocket ? "api.routes.socket" : "api.routes.noNumbers")}</p>{/if}
      {#if rows.length && (kind === Kind.REST || !d.autoDeploy)}<p class="muted">{t(kind === Kind.REST ? "api.targets.note" : "api.routes.note")}</p>{/if}
    </div>
    <div class="panel">
      <div class="bar"><strong>{t("service.config")}</strong></div>
      <dl>
        <dt>{t("instance.type")}</dt>
        <dd>{kindName(d.stage.kind)}{#if d.stage.private}, {t("api.private")}{/if}</dd>
        {#if d.description}
          <dt>{t("api.description")}</dt>
          <dd>{d.description}</dd>
        {/if}
        <dt>{t("apis.address")}</dt>
        <dd>
          {#each d.stage.addresses ?? [] as address (address)}<div>{address}</div>{/each}
          {#if d.stage.url}<div>{d.stage.url}</div>{:else if !d.stage.addresses?.length}–{/if}
          {#if d.addressesError}<div class="muted" title={d.addressesError}>{t("apis.addresses.failed")}</div>{/if}
        </dd>
        <dt>{t("api.auth")}</dt>
        <dd>
          {#each authorizations as way (`${way.authorization}|${way.authorizer}`)}<div>{authorizationText(way)}{#if authorizations.length > 1}, <span class="muted">{t("api.auth.routes", { count: number(way.count) })}</span>{/if}</div>{:else}–{/each}
        </dd>
        <dt>Deployment</dt>
        <dd title={d.deploymentError || d.deployment?.id}>
          {#if d.deployment}{dateTime(new Date(d.deployment.created), language)}{#if d.deployment.description}, {d.deployment.description}{/if}{:else}<span class="muted">{d.deploymentError ? t("service.unreadable") : "–"}</span>{/if}
          {#if d.canary}<div class="late">{t("api.canary", { percent: number(d.canary) })}</div>{/if}
          {#if d.autoDeploy}<span class="muted">({t("api.autoDeploy")})</span>
          {:else if d.deployment && stage.protection !== Protection.ProtectionReadOnly}<div><button type="button" class="link" onclick={() => (redeploying = d)}>{t("apiDeploy.action")}</button></div>{/if}
        </dd>
        <dt>{t("api.throttling")}</dt>
        <dd>{#if d.throttling}{t("api.throttling.value", { rate: number(d.throttling.rate), burst: number(d.throttling.burst) })}{:else}<span class="muted">{t("api.throttling.none")}</span>{/if}</dd>
        <dt>{t("api.accessLog")}</dt>
        <dd title={d.accessLog?.arn}>
          {#if d.accessLog}{@render link(d.accessLog.group || d.accessLog.arn, logGroup ? { stageId: stage.id, view: "logGroup", group: logGroup } : undefined)}{#if !d.accessLog.readable}<div class="muted">{t("api.accessLog.unreadable")}</div>{/if}{:else}<span class="muted">{t("api.accessLog.none")}</span>{/if}
        </dd>
      </dl>
    </div>
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>
{#if redeploying}
  <RedeployDialog {stage} details={redeploying} onchange={() => details.refresh()} onclose={() => (redeploying = undefined)} />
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
  .target {
    width: 28%;
  }
  .sum {
    width: 72px;
  }
  .errors {
    width: 60px;
  }
  .latency {
    width: 80px;
  }
  .number {
    padding-right: 10px;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  td {
    height: auto;
    padding-top: 6px;
    padding-bottom: 6px;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .late {
    color: var(--warn);
  }
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--bad);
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
