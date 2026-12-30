<script lang="ts">
  import { Service } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "./Button.svelte";
  import { consoleUrl, type ConsolePlace } from "./consoleLinks";
  import { accountId, roleOf } from "./format";
  import Icon from "./Icon.svelte";
  import { Loader } from "./loader.svelte";
  import { t } from "./preferences.svelte";
  import { stages } from "./stages.svelte";

  /** Opens the page of a resource in the AWS console, in the browser. */
  let {
    stage,
    place,
    label = "",
    hint = t("aws.open"),
  }: { stage: Stage; place: ConsolePlace; /** The text on the button, which otherwise only has an icon. */ label?: string; /** What the button is for. */ hint?: string } = $props();

  const url = $derived(consoleUrl(stage.region, place));
  const account = $derived(accountId(stage.accountId));
  const identity = $derived(stages.views.find((v) => v.stage.id === stage.id)?.status.identity ?? "");
  const note = $derived(t("aws.note", { account, name: roleOf(identity) }));

  // The page opens even if the user has gone on to another view in the meantime.
  const opening = new Loader<void>();
</script>

{#if url}
  {#if opening.error}<span role="alert">{opening.error}</span>{/if}
  <Button disabled={opening.loading} aria-label={label || t("aws.open")} title={[hint, note].join("\n")} onclick={() => opening.load(Service.OpenConsole(stage.id, url))}><Icon name="cloud" />{label}</Button>
{/if}

<style>
  span {
    color: var(--bad);
  }
</style>
