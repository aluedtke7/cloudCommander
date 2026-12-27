<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import type { Answer } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import LogView from "../logs/LogView.svelte";
  import { mayStillAppear } from "../stepfunctions/tasks";
  import { callOfAnswer } from "./functions";
  import { InvocationLines } from "./invocationLog.svelte";
  import { InvocationSearch } from "./invocationSearch";

  /** The log that belongs to an answer. The parent creates a new one for every answer. */
  let { stage, name, answer, onlog }: { stage: Stage; name: string; answer: Answer; onlog: () => void } = $props();

  // svelte-ignore state_referenced_locally
  const search = new InvocationSearch(stage.id, usePane());
  const { found } = search;
  const waiting = () => mayStillAppear({ state: "succeeded", ...answer }, Date.now());
  const find = () => search.find(callOfAnswer(name, answer), waiting);
  untrack(find);
  onDestroy(() => search.stop());

  const invocation = $derived(found.value?.invocation);
  $effect(() => {
    if (invocation) untrack(onlog);
  });
</script>

{#if found.error}
  <Problem error={found.error} retry={find} />
{:else if invocation}
  <LogView {stage} open={() => new InvocationLines(stage.id, found.value!.function.logGroup, invocation)} {name} />
{:else}
  <p role="status">{t(!found.value ? "list.loading" : waiting() ? "invocation.soon" : found.value.missing ? "invocations.missing" : "invocation.notFound")}</p>
{/if}

<style>
  p {
    padding: 14px;
    color: var(--muted);
    text-align: center;
  }
</style>
