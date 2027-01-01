<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "./Button.svelte";
  import { accountId, errorText, roleOf } from "./format";
  import { t } from "./preferences.svelte";
  import { withKeys } from "./shortcuts";
  import { stages } from "./stages.svelte";

  /** Asks before something changes in AWS, as strictly as the stage wants. Go checks it again. */
  let {
    stage,
    title,
    resource,
    facts,
    note,
    action,
    danger = false,
    valid = true,
    wide = false,
    run,
    onclose,
    children,
  }: {
    stage: Stage;
    title: string;
    /** The name the user has to type, if the stage asks for it. */
    resource: string;
    facts: { label: string; value: string }[];
    /** What will happen. */
    note: string;
    /** The text of the button that does it. */
    action: string;
    /** Whether something ends that cannot be brought back. */
    danger?: boolean;
    /** Whether what the user has chosen can be done. */
    valid?: boolean;
    /** Whether the content needs more room. */
    wide?: boolean;
    /** Makes the change. It gets what the user has typed. */
    run: (typed: string) => Promise<void>;
    onclose: () => void;
    /** What the user can choose. It gets whether the change is being made. */
    children?: Snippet<[boolean]>;
  } = $props();

  const id = $props.id();
  let dialog: HTMLDialogElement;
  let typed = $state("");
  let running = $state(false);
  let error = $state("");
  const typing = $derived(stage.protection !== Protection.ProtectionConfirm);
  const ready = $derived(!running && valid && (!typing || typed === resource));
  const identity = $derived(stages.views.find((v) => v.stage.id === stage.id)?.status.identity ?? "");
  onMount(() => dialog.showModal());

  async function confirm(e: SubmitEvent) {
    e.preventDefault();
    if (!ready) return;
    running = true;
    error = "";
    try {
      await run(typed);
      dialog?.close(); // gone if the change has led to another view
    } catch (problem) {
      error = errorText(problem);
    }
    running = false;
  }
</script>

<!-- Escape closes a modal dialog by itself, but the result of a change must not get lost. -->
<dialog bind:this={dialog} class={{ wide }} {onclose} oncancel={(e) => running && e.preventDefault()} aria-labelledby="{id}-title" aria-describedby="{id}-note">
  <header class="stage-{stage.color}"><strong>{stage.name}</strong> {accountId(stage.accountId)} · {stage.region}</header>
  <form onsubmit={confirm}>
    <h2 id="{id}-title">{title}</h2>
    <dl>
      {#each [...facts, ...(identity ? [{ label: t("confirm.identity"), value: roleOf(identity) }] : [])] as { label, value } (label)}
        <dt>{label}</dt>
        <dd>{value}</dd>
      {/each}
    </dl>
    {@render children?.(running)}
    <p id="{id}-note">{note}</p>
    {#if typing}
      <label for="{id}-name">{t("confirm.type.before")} <strong>{resource}</strong>{t("confirm.type.after")}</label>
      <!-- svelte-ignore a11y_autofocus -->
      <input id="{id}-name" class="control" autocomplete="off" autocapitalize="off" spellcheck="false" autofocus disabled={running} bind:value={typed} />
    {/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <footer>
      <!-- svelte-ignore a11y_autofocus -->
      <Button autofocus={!typing} disabled={running} title={withKeys(t("button.cancel"), "cancel")} onclick={() => dialog.close()}>{t("button.cancel")}</Button>
      <Button type="submit" primary {danger} disabled={!ready}>{running ? t("confirm.running") : action}</Button>
    </footer>
  </form>
</dialog>

<style>
  dialog {
    width: min(460px, 88vw);
    padding: 0;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--bg);
    color: var(--text);
    box-shadow: 0 16px 48px rgb(0 0 0 / 0.3);
  }
  dialog.wide {
    width: min(620px, 88vw);
  }
  dialog::backdrop {
    background: rgb(0 0 0 / 0.28);
  }
  header {
    padding: 8px 18px;
    border-bottom: 1px solid var(--line);
    background: var(--stage-bg);
  }
  header strong {
    margin-right: 4px;
    color: var(--stage);
  }
  form {
    padding: 16px 18px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  h2 {
    font-size: 15px;
    overflow-wrap: anywhere;
  }
  dl {
    margin: 0;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 5px 14px;
  }
  dt {
    color: var(--muted);
  }
  dd {
    min-width: 0;
    margin: 0;
    overflow-wrap: anywhere;
  }
  label {
    margin-bottom: -6px;
    overflow-wrap: anywhere;
  }
  .error {
    color: var(--bad);
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  footer {
    margin-top: 6px;
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
