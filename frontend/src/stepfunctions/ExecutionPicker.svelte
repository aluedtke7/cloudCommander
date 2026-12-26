<script lang="ts" module>
  import type { Execution } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";

  /** An execution in any stage. */
  export type Chosen = { stage: Stage; execution: Execution };
</script>

<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import {
    Service,
    type Detail,
    type ExecutionPage,
    type StateMachine,
  } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { State } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import { ExecutionStatus } from "../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types";
  import Button from "../lib/Button.svelte";
  import { dateTime, nameOf, shortName } from "../lib/format";
  import { Loader } from "../lib/loader.svelte";
  import { lasted } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { stages } from "../lib/stages.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";

  /** Chooses an execution to compare with, also from another stage. */
  let {
    stage,
    detail,
    onchoose,
    oncancel,
  }: { stage: Stage; detail: Detail; onchoose: (chosen: Chosen) => void; oncancel: () => void } = $props();

  // svelte-ignore state_referenced_locally
  let stageId = $state(stage.id);
  /** The ARN of a state machine or a Map Run. */
  let parent = $state("");
  let earlier = $state.raw<Execution[]>([]);
  const id = $props.id();
  const machines = new Loader<StateMachine[] | null>();
  const page = new Loader<ExecutionPage>();
  onDestroy(() => {
    machines.cancel();
    page.cancel();
  });

  const language = $derived(preferences.view.activeLanguage);
  const available = $derived(stages.views.filter((v) => v.status.state === State.StateSignedIn).map((v) => v.stage));
  const executions = $derived([...earlier, ...(page.value?.executions ?? [])]);
  const mapRun = $derived(stageId === stage.id ? detail.mapRun : "");

  untrack(loadMachines);

  async function loadMachines() {
    parent = "";
    clear();
    const chosen = stageId;
    await machines.load(Service.StateMachines(chosen));
    // The same state machine is what the user most likely looks for.
    if (chosen === stageId && !parent) choose(mapRun || sameMachine());
  }

  function sameMachine(): string {
    return machines.value?.find((m) => m.name === nameOf(detail.stateMachine))?.arn ?? "";
  }

  function choose(arn: string) {
    parent = arn;
    clear();
    if (arn) load("");
  }

  function clear() {
    page.cancel();
    page.value = undefined;
    earlier = [];
  }

  function load(next: string) {
    earlier = executions;
    page.load(Service.Executions(stageId, parent, ExecutionStatus.$zero, new Date(0).toISOString(), null, next));
  }

  function take(execution: Execution) {
    const owner = available.find((s) => s.id === stageId);
    if (owner) onchoose({ stage: owner, execution });
  }
</script>

<div class="picker">
  <div class="fields">
    <strong>{t("picker.title")}</strong>
    <span class="end"></span>
    <Button onclick={oncancel}>{t("button.cancel")}</Button>
    <label for="{id}-stage">{t("picker.stage")}</label>
    <select id="{id}-stage" class="control" bind:value={stageId} onchange={loadMachines}>
      {#each available as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
    </select>
    <label for="{id}-machine">{t("picker.stateMachine")}</label>
    <select
      id="{id}-machine"
      class="control"
      disabled={!machines.value}
      value={parent}
      onchange={(e) => choose(e.currentTarget.value)}
    >
      <option value="" disabled>{t(machines.loading ? "list.loading" : "picker.choose")}</option>
      {#if mapRun}<option value={mapRun}>{t("picker.mapRun")}</option>{/if}
      {#each machines.value ?? [] as m (m.arn)}<option value={m.arn}>{m.name}</option>{/each}
    </select>
  </div>
  {#if machines.error}<Problem error={machines.error} retry={loadMachines} />{/if}
  {#if page.error}<Problem error={page.error} retry={() => choose(parent)} />{/if}
  <ul>
    {#each executions as e (e.arn)}
      <li>
        <button type="button" title={e.name} onclick={() => take(e)}>
          <StatusLabel status={e.status} />
          <strong>{shortName(e.name)}</strong>
          <span class="muted">{dateTime(new Date(e.started), language)} · {lasted(e)}</span>
        </button>
      </li>
    {/each}
  </ul>
  {#if page.loading}
    <p role="status">{t("list.loading")}</p>
  {:else if page.value?.next}
    <p><Button onclick={() => load(page.value!.next)}>{t("executions.more")}</Button></p>
  {:else if page.value && !executions.length}
    <p>{t("picker.empty")}</p>
  {/if}
</div>

<style>
  .picker {
    min-width: 0;
    overflow: auto;
  }
  .fields {
    padding: 10px 12px;
    display: grid;
    grid-template-columns: auto 1fr auto;
    align-items: center;
    gap: 8px 12px;
    border-bottom: 1px solid var(--line);
  }
  select {
    min-width: 0;
    grid-column: 2 / -1;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li button {
    width: 100%;
    padding: 7px 12px;
    display: grid;
    grid-template-columns: 124px minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: transparent;
    text-align: left;
    white-space: nowrap;
  }
  li button:hover {
    background: var(--selected);
  }
  li strong {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  p {
    padding: 12px;
    color: var(--muted);
    text-align: center;
  }
</style>
