<script lang="ts">
  import type { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import { Service, type StateMachine } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, errorText } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { useNavigation } from "../lib/workspace.svelte";

  const navigation = useNavigation();
  let { stage }: { stage: Stage } = $props();

  let machines = $state.raw<StateMachine[] | null>(null);
  let search = $state("");
  let error = $state("");
  let call: CancellablePromise<unknown> | undefined;
  const visible = $derived(
    (machines ?? []).filter((m) => m.name.toLowerCase().includes(search.trim().toLowerCase())),
  );
  onDestroy(() => call?.cancel());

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

  function open(m: StateMachine) {
    navigation.go({ stageId: stage.id, view: "executions", stateMachine: m.arn });
  }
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
        bind:value={search}
      />
      {#if machines}<span>{t("machines.count", { count: String(visible.length) })}</span>{/if}
    </div>
    <div class="scroll">
      <table>
        <thead><tr><th>{t("machines.name")}</th><th>{t("machines.created")}</th></tr></thead>
        <tbody>
          {#each visible as m (m.arn)}
            <tr onclick={() => open(m)}>
              <td>
                <button type="button" onclick={(e) => (e.stopPropagation(), open(m))}>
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
  td:last-child,
  th:last-child {
    width: 180px;
  }
</style>
