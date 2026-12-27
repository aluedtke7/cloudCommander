<script lang="ts">
  import { onDestroy } from "svelte";
  import { Service, type Origin, type OriginSearch } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import { Loader } from "./loader.svelte";
  import { t } from "./preferences.svelte";
  import { useNavigation } from "./workspace.svelte";

  /** Leads to the execution that started something, or looks for it. */
  let {
    stageId,
    id,
    started,
    origin,
    onfound,
  }: {
    stageId: string;
    /** The ARN of an ECS task, or the request ID of a Lambda function. */
    id: string;
    started: string;
    origin: Origin | undefined;
    onfound: (origin: Origin) => void;
  } = $props();

  const navigation = useNavigation();
  const search = new Loader<OriginSearch>();
  onDestroy(() => search.cancel());

  async function find() {
    await search.load(Service.FindOrigin(stageId, id, started));
    if (search.value?.origin.execution) onfound(search.value.origin);
  }
</script>

{#if origin}
  <Button onclick={() => navigation.go({ stageId, view: "execution", execution: origin.execution, step: origin.step })}>
    <Icon name="flow" />{t("preview.open")}
  </Button>
{:else if search.loading}
  <span class="muted" role="status">{t("tasks.searching")}</span>
  <Button onclick={() => search.cancel()}>{t("button.cancel")}</Button>
{:else if search.value}
  <span class="muted">{t(search.value.complete ? "tasks.noOrigin" : "tasks.noOriginYet")}</span>
{:else}
  <Button onclick={find}>{t("tasks.findOrigin")}</Button>
{/if}
{#if search.error}<span class="bad" role="alert">{search.error}</span>{/if}

<style>
  .bad {
    color: var(--bad);
  }
</style>
