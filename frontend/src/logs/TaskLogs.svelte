<script lang="ts">
  import { Service, type TaskRef } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { nameOf } from "../lib/format";
  import { LogLines } from "./logLines.svelte";
  import LogView from "./LogView.svelte";

  /** Shows what the containers of ECS tasks write, and follows them while they run. */
  let {
    stage,
    tasks,
    ended,
    stateMachine,
  }: {
    stage: Stage;
    tasks: TaskRef[];
    /** When the last of the tasks ended, or undefined while one may still run. */
    ended: Date | undefined;
    /** The ARN of the state machine that remembers which container the user has chosen. */
    stateMachine?: string;
  } = $props();

  const name = $derived(
    [tasks[0].definition.replace(/.*\//, "").replace(":", "-"), ...(tasks.length === 1 ? [nameOf(tasks[0].arn).slice(0, 8)] : [])].join("_"),
  );
</script>

<LogView {stage} open={(pane) => new LogLines(stage.id, () => Service.LogSources(stage.id, tasks), () => ended, pane)} {name} {stateMachine} />
