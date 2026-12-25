<script lang="ts">
  import { State, type Status } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import { hoursAndMinutes } from "./format";
  import type { Key } from "./i18n";
  import Icon, { type IconName } from "./Icon.svelte";
  import { t } from "./preferences.svelte";
  import { stages } from "./stages.svelte";

  let { status }: { status: Status } = $props();

  const looks: Record<string, [IconName, string]> = {
    [State.StateChecking]: ["refresh", "muted"],
    [State.StateSignedIn]: ["ok", "ok"],
    [State.StateSignedOut]: ["key", "muted"],
    [State.StateExpired]: ["key", "bad"],
    [State.StateFailed]: ["cross", "bad"],
  };
  const [icon, tone] = $derived(looks[status.state] ?? looks[State.StateChecking]);
  const text = $derived(
    status.state === State.StateSignedIn && status.expires
      ? t("signin.signedInFor", hoursAndMinutes(new Date(status.expires).getTime() - stages.now))
      : t(`signin.${status.state}` as Key),
  );
</script>

<span class={tone}><Icon name={icon} size={12} />{text}</span>

<style>
  span {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 12px;
    font-weight: 600;
  }
  .ok {
    color: var(--ok);
  }
  .bad {
    color: var(--bad);
  }
  .muted {
    color: var(--muted);
  }
</style>
