<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Data } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { nameOf, shortName } from "../lib/format";
  import JsonInput from "../lib/JsonInput.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { pretty } from "./compare";
  import { isJson } from "./json";

  /** Asks for the input of a new execution and starts it. */
  let {
    stage,
    stateMachine,
    source,
    onstarted,
    onclose,
  }: {
    stage: Stage;
    stateMachine: string;
    /** The ARN of an execution whose input to begin with. */
    source?: string;
    onstarted: (execution: string) => void;
    onclose: () => void;
  } = $props();

  const name = $derived(nameOf(stateMachine));
  let input = $state("{}");
  const old = new Loader<Data>();
  onDestroy(() => old.cancel());

  async function loadInput() {
    if (!source) return;
    await old.load(Service.StepData(stage.id, source, "", 0));
    if (old.value) input = pretty(old.value.input);
  }
  untrack(loadInput);

  /** Without the old input, the user would start something else than intended. */
  const ready = $derived(!source || !!old.value);
  const valid = $derived(isJson(input));

  async function run(typed: string) {
    onstarted(await Service.Start(stage.id, stateMachine, input, typed));
  }
</script>

<ConfirmDialog
  {stage}
  title={t(source ? "start.again" : "start.title", { name })}
  resource={name}
  facts={source ? [{ label: t("start.source"), value: shortName(nameOf(source)) }] : []}
  note={t("start.note")}
  action={t("start.action")}
  valid={ready && valid}
  {run}
  {onclose}
>
  {#snippet children(running)}
    {#if old.error}
      <Problem error={old.error} retry={loadInput} />
    {:else}
      <JsonInput label={t("start.input")} disabled={running} loading={!ready} bind:value={input} />
    {/if}
  {/snippet}
</ConfirmDialog>
