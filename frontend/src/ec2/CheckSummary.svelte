<script lang="ts">
  import { CheckState, type Check } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ec2";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import StatusLabel from "../lib/StatusLabel.svelte";
  import { summary } from "./instances";

  /** How many checks an instance has passed. */
  let { checks, error }: { checks: Check[] | null; error?: string } = $props();

  const sum = $derived(summary(checks));
  const text = $derived(
    sum && [CheckState.CheckPassed, CheckState.CheckFailed].includes(sum.state) ? t("checks.sum", { passed: number(sum.passed), total: number(sum.total) }) : undefined,
  );
</script>

{#if sum}
  <StatusLabel status="check.{sum.state}" {text} title={t(`status.check.${sum.state as "passed"}`)} />
{:else if error}
  <span class="muted" title={error}>{t("service.unreadable")}</span>
{:else}
  <span class="muted">–</span>
{/if}
