<script lang="ts">
  import { onMount } from "svelte";
  import { Service, type Own } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";
  import Button from "../lib/Button.svelte";
  import { errorText } from "../lib/format";
  import { t } from "../lib/preferences.svelte";
  import { withKeys } from "../lib/shortcuts";

  /** Asks before a dashboard of the user is deleted. Nothing changes in AWS. */
  let { dashboard, onclose }: { dashboard: Own; onclose: () => void } = $props();

  const id = $props.id();
  let dialog: HTMLDialogElement;
  let error = $state("");
  onMount(() => dialog.showModal());

  async function remove() {
    try {
      await Service.DeleteOwn(dashboard.id);
      dialog?.close();
    } catch (e) {
      error = errorText(e);
    }
  }
</script>

<dialog bind:this={dialog} {onclose} aria-labelledby="{id}-title">
  <h2 id="{id}-title">{t("own.delete.title", { name: dashboard.name })}</h2>
  <p>{t("own.delete.note")}</p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <footer>
    <!-- svelte-ignore a11y_autofocus -->
    <Button autofocus title={withKeys(t("button.cancel"), "cancel")} onclick={() => dialog.close()}>{t("button.cancel")}</Button>
    <Button primary danger onclick={remove}>{t("own.delete.confirm")}</Button>
  </footer>
</dialog>

<style>
  dialog {
    width: min(420px, 88vw);
    padding: 16px 18px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
    color: var(--text);
    box-shadow: 0 16px 48px rgb(0 0 0 / 0.3);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 0.28);
  }
  h2 {
    font-size: 15px;
    overflow-wrap: anywhere;
  }
  p {
    padding-top: 10px;
  }
  .error {
    color: var(--bad);
    overflow-wrap: anywhere;
  }
  footer {
    margin-top: 16px;
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
