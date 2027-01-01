<script lang="ts">
  import type { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service as Containers, type ServiceDetail } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { Kind, type TaskStart, type Use, type Uses } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/uses";
  import RedeployDialog from "../ecs/RedeployDialog.svelte";
  import { nameOf } from "../lib/format";
  import Icon, { type IconName } from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import type { Route } from "../lib/navigation.svelte";
  import { Polled } from "../lib/polled.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import Warning from "../lib/Warning.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import { usersOf, type TaskGroup, type Users } from "./uses";

  /** Shows what uses a parameter, a secret, a table, a database or a cache. For the first two, it tells which tasks still have an old value. */
  let {
    stage,
    load,
    about,
    groupsOf,
    canRedeploy = true,
  }: {
    stage: Stage;
    /** Asks AWS. With fresh, whatever is known. */
    load: (fresh: boolean) => CancellablePromise<Uses>;
    /** What is used, unless it is a parameter or a secret. */
    about?: "table" | "database" | "cache";
    /** Tells which values tasks got when they were started. The others have no such value. */
    groupsOf?: (tasks: TaskStart[]) => TaskGroup[];
    /** Whether new tasks could start at all. */
    canRedeploy?: boolean;
  } = $props();

  const { navigation } = usePane();

  /** While a deployment replaces the tasks, looking again soon is worth it. */
  const deploymentTime = 10 * 60_000;
  let deployed = -Infinity;
  const isDeploying = () => Date.now() - deployed < deploymentTime;
  let fresh = false;
  const uses = new Polled(
    () => load(fresh || isDeploying()),
    () => (isDeploying() ? 15_000 : 300_000),
  );
  untrack(() => uses.refresh());
  const service = new Loader<ServiceDetail>();
  onDestroy(() => {
    uses.stop();
    service.cancel();
  });

  /** Who is affected if the setting gets a new value, or is deleted. */
  export function users(deletion: boolean): Users {
    return usersOf(uses.value, deletion);
  }

  /** Asks AWS again, whatever is known. */
  export function refresh() {
    fresh = true;
    uses.refresh();
    fresh = false;
  }

  const rows = $derived(
    (uses.value?.uses ?? []).map((use) => ({ use, groups: groupsOf && use.atStart && !use.selector ? groupsOf(use.tasks ?? []) : [] })),
  );
  const outdated = $derived(new Set(rows.filter((row) => isOutdated(row.groups)).map((row) => row.use.name)));
  const isOutdated = (groups: TaskGroup[]) => groups.some((g) => g.state === "old");

  const icons: Record<string, IconName> = { [Kind.Service]: "box", [Kind.Task]: "box", [Kind.Function]: "lambda", [Kind.StateMachine]: "flow" };
  const keyOf = ({ kind, arn, name, cluster, selector, atStart }: Use) => [kind, arn, name, cluster, selector, atStart].join("|");

  function routeOf({ kind, arn, cluster }: Use): Route {
    if (kind === Kind.Function) return { stageId: stage.id, view: "function", function: arn };
    if (kind === Kind.StateMachine) return { stageId: stage.id, view: "executions", stateMachine: arn };
    if (kind === Kind.Service) return { stageId: stage.id, view: "service", cluster, service: arn };
    return { stageId: stage.id, view: "cluster", cluster };
  }

  function textOf({ state, number: version, count }: TaskGroup): string {
    if (state === "unclear") return t("uses.tasks.unclear", { count: number(count) });
    if (version === undefined && state === "current") return t("uses.tasks.current", { count: number(count) });
    if (version === undefined) return t("uses.tasks.older", { count: number(count) });
    return t("uses.tasks", { count: number(count), version: number(version) });
  }

  /** The service whose tasks the user wants to replace. */
  let redeploying = $state.raw<Use>();
  function redeploy(use: Use) {
    redeploying = use;
    service.load(Containers.Details(stage.id, use.cluster, use.arn));
  }
  function deploymentBegun() {
    deployed = Date.now();
    uses.refresh();
  }
</script>

{#if outdated.size}
  <Warning>{t("uses.outdated", { names: [...outdated].join(", ") })}</Warning>
{/if}
{#if service.error && redeploying}<Problem error={service.error} retry={() => redeploy(redeploying!)} />{/if}
<div class="panel">
  <div class="bar"><strong>{t("uses.title")}</strong></div>
  {#if uses.error}
    <Problem error={uses.error} retry={refresh} />
  {:else if !uses.value}
    <p class="muted" role="status">{t("list.loading")}</p>
  {:else}
    {#if uses.value.error}<p class="muted">{t("uses.incomplete", { error: uses.value.error })}</p>{/if}
    {#if rows.length}
      <table>
        <thead>
          <tr>
            <th>{t("uses.resource")}</th>
            <th>{t(about === "table" ? "uses.variable.table" : "uses.variable")}</th>
            {#if groupsOf}<th class="got">{t("uses.value")}</th>{/if}
          </tr>
        </thead>
        <tbody>
          {#each rows as { use, groups } (keyOf(use))}
            <tr>
              <td title={use.cluster ? `${nameOf(use.cluster)} / ${use.name}` : use.name}>
                <button type="button" class="link" onclick={() => navigation.go(routeOf(use))}><Icon name={icons[use.kind]} size={13} /><span>{use.name}</span></button>
              </td>
              <td title={use.variables?.join("\n")}><code>{use.variables?.join(", ") || "–"}</code></td>
              {#if groupsOf}
                <td class="got">
                  {#if use.selector}
                    <span class="muted">{t("uses.fixed", { version: use.selector })}</span>
                  {:else if !use.atStart}
                    <span class="muted" title={t("uses.itself.note")}>{t("uses.itself")}</span>
                  {:else}
                    {#each groups as group (`${group.state}|${group.number}`)}
                      <div class={group.state} title={group.state === "unclear" ? t("uses.tasks.unclear.note") : undefined}>
                        {#if group.state !== "unclear"}<Icon name={group.state === "old" ? "warning" : "ok"} size={12} />{/if}{textOf(group)}
                      </div>
                    {:else}
                      <span class="muted">{t("uses.tasks.none")}</span>
                    {/each}
                    {#if use.kind === Kind.Service && canRedeploy && isOutdated(groups) && stage.protection !== Protection.ProtectionReadOnly}
                      <button type="button" class="link" disabled={service.loading} onclick={() => redeploy(use)}>{t("uses.redeploy")}</button>
                    {/if}
                  {/if}
                </td>
              {/if}
            </tr>
          {/each}
        </tbody>
      </table>
    {:else}
      <p class="muted">{t(about ? `uses.none.${about}` : "uses.none")}</p>
    {/if}
    <p class="muted note">{t(about ? `uses.note.${about}` : "uses.note")}</p>
  {/if}
</div>
{#if redeploying && service.value}
  <RedeployDialog
    {stage}
    cluster={redeploying.cluster}
    detail={service.value}
    ondeploy={deploymentBegun}
    onclose={() => {
      redeploying = undefined;
      service.value = undefined;
    }}
  />
{/if}

<style>
  .panel {
    flex: none;
  }
  p {
    padding: 10px 14px;
    overflow-wrap: anywhere;
  }
  .note {
    font-size: var(--note-size);
  }
  .got {
    width: 40%;
  }
  td.got {
    height: auto;
    padding-top: 5px;
    padding-bottom: 5px;
    white-space: normal;
  }
  td.got div {
    display: flex;
    align-items: center;
    gap: 5px;
    font-weight: 600;
  }
  .current {
    color: var(--ok);
  }
  .old {
    color: var(--warn);
  }
  .unclear {
    color: var(--muted);
  }
  .link {
    max-width: 100%;
    color: var(--accent);
    font-weight: 500;
  }
  .link span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  code {
    font-size: 12px;
  }
</style>
