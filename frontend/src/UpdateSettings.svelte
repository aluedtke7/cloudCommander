<script lang="ts">
  import { Service as Updates } from "../bindings/github.com/aluedtke7/cloudCommander/internal/update";
  import type { Settings } from "../bindings/github.com/aluedtke7/cloudCommander/internal/settings";
  import Button from "./lib/Button.svelte";
  import Check from "./lib/Check.svelte";
  import Group from "./lib/Group.svelte";
  import { t } from "./lib/preferences.svelte";

  let { value, onchange }: { value: Settings; onchange: (next: Settings) => void } = $props();

  let version = $state("");
  let checking = $state(false);
  let upToDate = $state(false);
  let error = $state("");

  const development = $derived(version === "0.0.0");
  Updates.Version().then((v) => (version = v));

  async function check() {
    checking = true;
    upToDate = false;
    error = "";
    try {
      // The update window opens by itself if there is a new version.
      upToDate = !(await Updates.Check());
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      checking = false;
    }
  }
</script>

<Group title={t("update.title")}>
  <div class="row">
    <span>{t("settings.version")}: {development ? t("settings.version.development") : version}</span>
    <Button disabled={checking || !version || development} onclick={check}>{t("settings.checkNow")}</Button>
  </div>
  <p role="status" class={{ error }}>
    {#if checking}{t("settings.checking")}{:else if upToDate}{t("settings.upToDate")}{:else if error}{t(
        "settings.checkFailed",
        { error },
      )}{/if}
  </p>
  <Check
    id="checkForUpdates"
    label={t("settings.checkForUpdates")}
    note={t("settings.checkForUpdates.note")}
    checked={value.checkForUpdates}
    onchange={(checkForUpdates) => onchange({ ...value, checkForUpdates })}
  />
</Group>

<style>
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
  }
  p {
    color: var(--muted);
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  p:empty {
    display: none;
  }
  .error {
    color: var(--bad);
  }
</style>
