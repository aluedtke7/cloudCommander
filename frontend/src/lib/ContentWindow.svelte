<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { hasParts, readJson } from "../stepfunctions/json";
  import { contentMenu, type Content, type ContentValue } from "./contentMenu.svelte";
  import JsonWindow from "./JsonWindow.svelte";
  import { number } from "./localized";
  import { t } from "./preferences.svelte";
  import Problem from "./Problem.svelte";
  import { Revealed } from "./revealed.svelte";
  import { stages } from "./stages.svelte";

  /** Shows the whole content of a parameter or a secret on top of the window. A secret one does not stay on the screen for long. */
  let { content, onclose }: { content: Content; onclose: () => void } = $props();

  const revealed = new Revealed<Content, ContentValue>();
  const reveal = () => revealed.show(content, content.load(), ({ secret }) => secret);
  untrack(reveal);
  onDestroy(() => revealed.hide());

  const value = $derived(revealed.shown?.value);
  const json = $derived(value && !value.binary && hasParts(readJson(value.text)) ? value.text : undefined);
  const stage = $derived(stages.views.find((v) => v.stage.id === content.stageId)?.stage.name);
  const subtitle = $derived([stage, value?.label, value?.secret && t("parameter.hides", { seconds: number(revealed.left) })].filter(Boolean).join(" · "));

  let wasShown = false;
  $effect(() => {
    if (value) wasShown = true;
    else if (wasShown) onclose();
  });
</script>

{#snippet waiting()}
  {#if revealed.error}
    <Problem error={revealed.error} title={t("parameter.show.failed")} retry={reveal} />
  {:else}
    <p role="status">{t("list.loading")}</p>
  {/if}
{/snippet}
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div onmousedown={contentMenu.rememberSelection} oncontextmenu={(e) => contentMenu.offer(e, undefined, value?.text)}>
  <JsonWindow
    id={content.name}
    title={content.name}
    {subtitle}
    text={value?.text ?? ""}
    {json}
    before={value?.binary ? t("secret.binary") : ""}
    exact
    {onclose}
    children={value ? undefined : waiting}
  />
</div>

<style>
  div {
    display: contents;
  }
  p {
    padding: 10px 14px;
  }
</style>
