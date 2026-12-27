<script lang="ts">
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import JsonInput from "../lib/JsonInput.svelte";
  import { t } from "../lib/preferences.svelte";
  import { isJson } from "../stepfunctions/json";
  import type { FunctionCall } from "./calls.svelte";

  /** Asks for the event of an invocation and begins it. */
  let { stage, call, onstarted, onclose }: { stage: Stage; call: FunctionCall; onstarted: () => void; onclose: () => void } = $props();

  // svelte-ignore state_referenced_locally
  let event = $state(call.event);

  async function run(typed: string) {
    await call.start(event, typed);
    onstarted();
  }
</script>

<ConfirmDialog
  {stage}
  title={t("invoke.title", { name: call.name })}
  resource={call.name}
  facts={[{ label: "Version", value: "$LATEST" }]}
  note={t("invoke.note")}
  action={t("invoke.confirm")}
  valid={isJson(event)}
  {run}
  {onclose}
>
  {#snippet children(running)}
    <JsonInput label="Event" disabled={running} bind:value={event} />
  {/snippet}
</ConfirmDialog>
