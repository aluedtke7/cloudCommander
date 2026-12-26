<script lang="ts">
  import { System } from "@wailsio/runtime";
  import Button from "../lib/Button.svelte";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import { t } from "../lib/preferences.svelte";
  import { logSaving } from "./logSaving.svelte";

  /** The button that saves a whole log, and how far it is. */
  let { disabled, onsave }: { disabled: boolean; onsave: () => void } = $props();
</script>

{#if logSaving.running}
  <span class="muted" role="status">{t("logs.saving", { count: number(logSaving.lines) })}</span>
  <Button onclick={() => logSaving.cancel()}>{t("button.cancel")}</Button>
{:else}
  {#if logSaving.finished !== undefined}
    <span class="muted" role="status">{t("logs.saved", { count: number(logSaving.finished) })}</span>
  {/if}
  <Button {disabled} onclick={onsave} aria-label={t("logs.save")} title="{t("logs.save")} ({System.IsMac() ? "⌘S" : "Ctrl+S"})">
    <Icon name="download" />
  </Button>
{/if}
