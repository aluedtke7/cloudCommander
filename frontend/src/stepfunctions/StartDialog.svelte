<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Data } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { nameOf, shortName } from "../lib/format";
  import { Loader } from "../lib/loader.svelte";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import { pretty } from "./compare";
  import { isJson } from "./json";

  /** Asks for the input of a new execution, starts it, and shows it. */
  let {
    stage,
    stateMachine,
    source,
    onclose,
  }: {
    stage: Stage;
    stateMachine: string;
    /** The ARN of an execution whose input to begin with. */
    source?: string;
    onclose: () => void;
  } = $props();

  const navigation = useNavigation();
  const id = $props.id();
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
    const execution = await Service.Start(stage.id, stateMachine, input, typed);
    navigation.go({ stageId: stage.id, view: "execution", execution });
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
      <label for="{id}-input">{t("start.input")}</label>
      <textarea
        id="{id}-input"
        rows="9"
        spellcheck="false"
        autocapitalize="off"
        disabled={running || !ready}
        aria-invalid={!valid}
        aria-describedby="{id}-problem"
        bind:value={input}
      ></textarea>
      <span id="{id}-problem" class={{ bad: !valid }} role="status">{t(!ready ? "list.loading" : valid ? "start.valid" : "start.invalid")}</span>
    {/if}
  {/snippet}
</ConfirmDialog>

<style>
  label {
    margin-bottom: -6px;
  }
  textarea {
    min-height: 80px;
    max-height: 40vh;
    padding: 8px 10px;
    resize: vertical;
    border: 1px solid var(--line);
    border-radius: min(var(--radius), 8px);
    background: var(--field);
    color: var(--text);
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.5;
  }
  textarea[aria-invalid="true"] {
    border-color: var(--bad);
  }
  span {
    margin-top: -6px;
    color: var(--muted);
    font-size: 11px;
  }
  .bad {
    color: var(--bad);
  }
</style>
