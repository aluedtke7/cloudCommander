<script lang="ts">
  import { Service, type Detail } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { nameOf, shortName } from "../lib/format";
  import { lasted } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import StartDialog from "./StartDialog.svelte";

  /** What the user can do with an execution, depending on how it is doing. */
  let { stage, detail, onchange }: { stage: Stage; detail: Detail; onchange: () => void } = $props();

  const navigation = useNavigation();
  const { execution, stateMachine } = $derived(detail);
  const machine = $derived(nameOf(stateMachine));
  const name = $derived(shortName(execution.name));
  const running = $derived(execution.status === "RUNNING");
  let asking = $state<"stop" | "redrive" | "restart">();
  const close = () => (asking = undefined);

  const onstarted = (started: string) => navigation.go({ stageId: stage.id, view: "execution", execution: started });

  async function stop(typed: string) {
    await Service.Stop(stage.id, execution.arn, typed);
    onchange();
  }

  async function redrive(typed: string) {
    await Service.Redrive(stage.id, execution.arn, typed);
    onchange();
  }
</script>

{#if stage.protection !== Protection.ProtectionReadOnly}
  {#if running}
    <Button danger onclick={() => (asking = "stop")}>{t("stop.action")}</Button>
  {:else}
    {#if detail.redrivable}
      <Button primary onclick={() => (asking = "redrive")}>{t("redrive.action")}</Button>
    {/if}
    <!-- The input of a child execution is a part of a Map, which the state machine does not take. -->
    {#if !detail.mapRun}
      <Button onclick={() => (asking = "restart")}>{t("start.againAction")}</Button>
    {/if}
  {/if}
{/if}

{#if asking === "restart"}
  <StartDialog {stage} {stateMachine} source={execution.arn} {onstarted} onclose={close} />
{:else if asking === "stop"}
  <ConfirmDialog
    {stage}
    title={t("stop.title", { name })}
    resource={machine}
    facts={[
      { label: "State Machine", value: machine },
      { label: t("stop.since"), value: lasted(execution) },
    ]}
    note={t("stop.note")}
    action={t("stop.confirm")}
    danger
    run={stop}
    onclose={close}
  />
{:else if asking === "redrive"}
  <ConfirmDialog
    {stage}
    title={t("redrive.title", { name })}
    resource={machine}
    facts={[
      { label: "State Machine", value: machine },
      ...(detail.error ? [{ label: t("data.error"), value: detail.error }] : []),
    ]}
    note={t("redrive.note")}
    action={t("redrive.action")}
    run={redrive}
    onclose={close}
  />
{/if}
