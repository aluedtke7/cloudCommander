<script lang="ts">
  import type { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import { Service, type StateMachine } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { BesideList } from "../lib/besideList.svelte";
  import Button from "../lib/Button.svelte";
  import { dateTime, errorText } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import type { Route } from "../lib/navigation.svelte";
  import { offerPlaces } from "../lib/placeMenu";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { follow, rowKeys } from "../lib/rowKeys.svelte";
  import { searchOf } from "../lib/searches.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";

  const pane = usePane();
  let { stage }: { stage: Stage } = $props();

  let machines = $state.raw<StateMachine[] | null>(null);
  // The parent creates a new view for every stage.
  // svelte-ignore state_referenced_locally
  const search = searchOf(stage.id, "stateMachines");
  let error = $state("");
  let call: CancellablePromise<unknown> | undefined;
  const visible = $derived(
    (machines ?? []).filter((m) => search.matches(m.name)),
  );
  onDestroy(() => {
    call?.cancel();
    beside.stop();
  });

  async function load() {
    error = "";
    const request = Service.StateMachines(stage.id);
    call = request;
    try {
      const found = await request;
      if (call === request) machines = found ?? [];
    } catch (e) {
      if (call === request) error = errorText(e);
    }
  }
  load();

  const routeOf = (m: StateMachine): Route => ({ stageId: stage.id, view: "executions", stateMachine: m.arn });
  const shown = $derived.by(() => {
    const route = pane.follower?.navigation.current;
    return route?.view === "executions" ? route.stateMachine : "";
  });
  const beside = new BesideList(pane, () => shown, () => visible, (m) => m.arn, routeOf);
</script>

<div class="view">
  <ViewHeader {stage} title="Step Functions">
    {#snippet actions()}
      <Button onclick={load} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if error}<Problem {error} retry={load} />{/if}
  <div class="panel">
    <div class="bar">
      <input
        class="control search"
        type="search"
        aria-label={t("machines.search")}
        placeholder={t("machines.search")}
        bind:value={search.text}
      />
      {#if machines}<span>{t("machines.count", { count: String(visible.length) })}</span>{/if}
    </div>
    <div class="scroll" {@attach rowKeys(`stateMachines|${stage.id}`, beside.step)}>
      <table>
        <thead><tr><th>{t("machines.name")}</th><th>{t("machines.created")}</th></tr></thead>
        <tbody>
          {#each visible as m (m.arn)}
            <tr class={{ selected: m.arn === beside.marked }} onclick={() => beside.choose(m)} oncontextmenu={(e) => offerPlaces(e, routeOf(m))} {@attach m.arn === beside.marked && follow}>
              <td>
                <button type="button" aria-pressed={m.arn === beside.marked}>
                  <Icon name="flow" />{m.name}
                </button>
              </td>
              <td>{dateTime(new Date(m.created), preferences.view.activeLanguage)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
      {#if !machines && !error}
        <p role="status">{t("list.loading")}</p>
      {:else if machines && !visible.length}
        <p>{t(machines.length ? "list.noMatch" : "machines.none")}</p>
      {/if}
    </div>
  </div>
</div>

<style>
  .panel {
    container-type: inline-size;
  }
  tr.selected {
    background: var(--selected);
  }
  td:last-child,
  th:last-child {
    width: 180px;
  }
  @container (width < 600px) {
    td:last-child,
    th:last-child {
      width: 130px;
    }
  }
</style>
