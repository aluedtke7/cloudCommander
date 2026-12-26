<script lang="ts">
  import type { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import { Service, State, Step, type View } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import Button from "./Button.svelte";
  import { errorText } from "./format";
  import Icon from "./Icon.svelte";
  import { t } from "./preferences.svelte";
  import { signInProblem } from "./signInProblem";

  /** What the user can do to sign in to a stage. */
  let { view }: { view: View } = $props();

  let running = $state.raw<CancellablePromise<void>>();
  let code = $state("");
  let error = $state("");

  const status = $derived(view.status);
  const id = $props.id();
  onDestroy(() => running?.cancel());

  async function signIn() {
    error = "";
    const call = Service.SignIn(view.stage.id, code);
    running = call;
    try {
      await call;
    } catch (e) {
      // Cancelled by the user, or replaced by a new try.
      if (running === call) error = errorText(e);
    } finally {
      if (running === call) running = undefined;
      code = "";
    }
  }

  function cancel() {
    const call = running;
    running = undefined;
    call?.cancel();
  }
</script>

{#if running && status.step === Step.StepBrowser}
  <div class="actions">
    <span role="status">{t("signin.waiting")}</span>
    <Button onclick={cancel}>{t("button.cancel")}</Button>
  </div>
{:else}
  <form
    class="actions"
    onsubmit={(e) => {
      e.preventDefault();
      signIn();
    }}
  >
    {#if status.step === Step.StepCode}
      <label for={id}>{t("signin.code")}</label>
      <input
        {id}
        class="control"
        inputmode="numeric"
        autocomplete="off"
        maxlength="6"
        placeholder={t("signin.code.hint")}
        bind:value={code}
      />
      <Button type="submit" primary disabled={!!running || !/^\d{6}$/.test(code)}>{t("signin.signIn")}</Button>
    {:else if status.step === Step.StepBrowser}
      <Button type="submit" primary={status.state !== State.StateSignedIn}>
        <Icon name="window" />{t(status.state === State.StateSignedIn ? "signin.again" : "signin.browser")}
      </Button>
    {:else}
      <Button type="submit" disabled={!!running}>{t("signin.check")}</Button>
    {/if}
  </form>
{/if}
{#if status.step === Step.StepCode && status.device}
  <small>{t("signin.device", { device: status.device })}</small>
{/if}
{#if error}<p role="alert">{signInProblem(error)}</p>{/if}

<style>
  .actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  input {
    width: 90px;
  }
  span {
    color: var(--muted);
  }
  small {
    color: var(--muted);
  }
  p {
    color: var(--bad);
  }
  small,
  p {
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
</style>
