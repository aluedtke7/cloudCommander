<script lang="ts" module>
  import type { IconName } from "./Icon.svelte";

  type Tone = "ok" | "bad" | "run" | "idle";
  // Executions and steps, as Go names them.
  const looks: Record<string, [IconName, Tone]> = {
    RUNNING: ["refresh", "run"],
    SUCCEEDED: ["ok", "ok"],
    FAILED: ["cross", "bad"],
    TIMED_OUT: ["clock", "bad"],
    ABORTED: ["stop", "idle"],
    PENDING_REDRIVE: ["refresh", "idle"],
    waiting: ["dashed", "idle"],
    running: ["refresh", "run"],
    succeeded: ["ok", "ok"],
    failed: ["cross", "bad"],
    aborted: ["stop", "idle"],
    started: ["ok", "idle"],
    starting: ["clock", "run"],
    stopping: ["clock", "idle"],
    stopped: ["stop", "idle"],
    // ECS services and their deployments.
    steady: ["ok", "ok"],
    deploying: ["refresh", "run"],
    deploymentFailed: ["cross", "bad"],
    short: ["cross", "bad"],
    idle: ["dashed", "idle"],
    current: ["ok", "ok"],
    PENDING: ["clock", "run"],
    IN_PROGRESS: ["refresh", "run"],
    SUCCESSFUL: ["ok", "idle"],
    STOPPED: ["stop", "idle"],
    STOP_REQUESTED: ["clock", "idle"],
    ROLLBACK_REQUESTED: ["refresh", "bad"],
    ROLLBACK_IN_PROGRESS: ["refresh", "bad"],
    ROLLBACK_SUCCESSFUL: ["cross", "bad"],
    ROLLBACK_FAILED: ["cross", "bad"],
    // Lambda functions and their invocations.
    active: ["ok", "ok"],
    creating: ["clock", "run"],
    updating: ["refresh", "run"],
    inactive: ["dashed", "idle"],
    functionFailed: ["cross", "bad"],
    updateFailed: ["cross", "bad"],
    // EC2 instances and their checks.
    "instance.pending": ["clock", "run"],
    "instance.running": ["ok", "ok"],
    "instance.stopping": ["clock", "idle"],
    "instance.stopped": ["stop", "idle"],
    "instance.shutting-down": ["clock", "idle"],
    "instance.terminated": ["cross", "idle"],
    "check.passed": ["ok", "ok"],
    "check.failed": ["cross", "bad"],
    "check.starting": ["clock", "run"],
    "check.unknown": ["dashed", "idle"],
    "alarm.ALARM": ["cross", "bad"],
    "alarm.OK": ["ok", "ok"],
    "alarm.INSUFFICIENT_DATA": ["dashed", "idle"],
    "alarm.gone": ["dashed", "idle"],
    "invocation.ended": ["ok", "idle"],
    "invocation.failed": ["cross", "bad"],
    "invocation.timeout": ["clock", "bad"],
  };
</script>

<script lang="ts">
  import type { Key } from "./i18n";
  import Icon from "./Icon.svelte";
  import { t } from "./preferences.svelte";

  let {
    status,
    text = t(`status.${status}` as Key),
    title,
  }: { status: string; text?: string; title?: string } = $props();
  const [icon, tone] = $derived(looks[status] ?? ["dashed", "idle"]);
</script>

<span class={tone} {title}><Icon name={icon} size={13} />{text}</span>

<style>
  span {
    min-width: 0;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-weight: 600;
    white-space: nowrap;
  }
  .ok {
    color: var(--ok);
  }
  .bad {
    color: var(--bad);
  }
  .run {
    color: var(--accent);
  }
  .idle {
    color: var(--muted);
  }
</style>
