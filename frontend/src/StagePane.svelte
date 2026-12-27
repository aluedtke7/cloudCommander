<script lang="ts">
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import { State, Step, type View } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import Button from "./lib/Button.svelte";
  import { accountId } from "./lib/format";
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";
  import SignIn from "./lib/SignIn.svelte";
  import StageStatus from "./lib/StageStatus.svelte";
  import { useNavigation } from "./lib/workspace.svelte";

  const navigation = useNavigation();
  let { view }: { view: View } = $props();

  const stage = $derived(view.stage);
  const status = $derived(view.status);
</script>

<section class="stage-{stage.color}">
  <header>
    <strong>{stage.name}</strong>
    <span>{accountId(stage.accountId)} · {stage.region}</span>
  </header>
  <div class="body">
    {#if status.state === State.StateChecking}
      <StageStatus {status} />
    {:else if status.state === State.StateSignedIn}
      <StageStatus {status} />
      <p class="identity">{status.identity}</p>
      <Button primary onclick={() => navigation.go({ stageId: stage.id, view: "stateMachines" })}>
        <Icon name="flow" />Step Functions
      </Button>
      <Button primary onclick={() => navigation.go({ stageId: stage.id, view: "clusters" })}><Icon name="box" />ECS</Button>
      <Button primary onclick={() => navigation.go({ stageId: stage.id, view: "functions" })}><Icon name="lambda" />Lambda</Button>
      <Button primary onclick={() => navigation.go({ stageId: stage.id, view: "repositories" })}><Icon name="layers" />ECR</Button>
      <Button primary onclick={() => navigation.go({ stageId: stage.id, view: "logGroups" })}><Icon name="lines" />CloudWatch Logs</Button>
    {:else}
      <span class="icon"><Icon name={status.state === State.StateFailed ? "cross" : "key"} size={22} /></span>
      <h1>
        {t(
          status.state === State.StateExpired
            ? "stage.expired"
            : status.state === State.StateSignedOut
              ? "stage.signedOut"
              : "stage.failed",
          { name: stage.name },
        )}
      </h1>
      {#if status.state === State.StateFailed}
        <p class="error">{status.error}</p>
      {:else}
        <p>{t(status.step === Step.StepCode ? "stage.signIn.code" : "stage.signIn.browser")}</p>
      {/if}
      <SignIn {view} />
      <Button onclick={() => Windows.OpenSettings(stage.id)}>{t("stage.change")}</Button>
    {/if}
  </div>
</section>

<style>
  section {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  header {
    flex: none;
    padding: 10px 18px;
    display: flex;
    align-items: baseline;
    gap: 8px;
    border-bottom: 1px solid var(--line);
    background: var(--stage-bg);
  }
  strong {
    color: var(--stage);
    font-size: 14px;
  }
  .body {
    flex: 1;
    padding: 24px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 12px;
    text-align: center;
  }
  .icon {
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border-radius: var(--radius-control);
    background: var(--stage-bg);
    color: var(--stage);
  }
  h1 {
    font-size: 16px;
  }
  p {
    max-width: 420px;
    color: var(--muted);
    overflow-wrap: anywhere;
  }
  .identity,
  .error {
    user-select: text;
    -webkit-user-select: text;
  }
  .error {
    color: var(--bad);
  }
</style>
