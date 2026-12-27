<script lang="ts">
  import Button from "./Button.svelte";
  import { t } from "./preferences.svelte";

  /** Something that has failed. Unless the title says otherwise, it could not be loaded. */
  let { error, title = t("problem.title"), retry }: { error: string; title?: string; retry: () => void } = $props();
</script>

<div role="alert">
  <p><strong>{title}</strong><br />{error}</p>
  <Button onclick={retry}>{t("problem.retry")}</Button>
</div>

<style>
  div {
    flex: none;
    padding: 9px 12px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    border-radius: var(--radius);
    background: var(--bad-bg);
  }
  strong {
    color: var(--bad);
  }
  p {
    min-width: 0;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
</style>
