<script lang="ts">
  import Icon from "./Icon.svelte";
  import JsonInput from "./JsonInput.svelte";
  import { attributeTypes, fitsType, mostAttributes, type MessageDraft } from "./messageDraft.svelte";
  import { t } from "./preferences.svelte";

  /** Asks for the content and the attributes of a message. */
  let { draft, typed = false, disabled }: { draft: MessageDraft; /** Whether the type of an attribute matters. */ typed?: boolean; disabled: boolean } = $props();

  const id = $props.id();
</script>

<JsonInput label={t("message.body")} text {disabled} bind:value={draft.body} />
{#if draft.fifo}
  <div class="pair">
    <label for="{id}-group">{t("message.group")}<input id="{id}-group" class="control" autocomplete="off" spellcheck="false" {disabled} bind:value={draft.group} /></label>
    <label for="{id}-dedup">
      {t("message.deduplication")}
      <input id="{id}-dedup" class="control" autocomplete="off" spellcheck="false" {disabled} placeholder={draft.contentDeduplication ? t("message.deduplication.content") : ""} bind:value={draft.deduplication} />
    </label>
  </div>
{/if}
{#each draft.attributes as attribute, i (i)}
  {const wrong = $derived(!!attribute.value && !fitsType(attribute))}
  <div class="pair">
    <label for="{id}-name-{i}">{t("message.attribute")}<input id="{id}-name-{i}" class="control" autocomplete="off" spellcheck="false" {disabled} bind:value={attribute.name} /></label>
    {#if typed}
      <label class="type" for="{id}-type-{i}">
        {t("message.type")}
        <select id="{id}-type-{i}" class="control" {disabled} bind:value={attribute.type}>
          {#each attributeTypes as type (type)}<option value={type}>{t(`message.type.${type}`)}</option>{/each}
        </select>
      </label>
    {/if}
    <label for="{id}-value-{i}">
      {t("message.value")}
      <input
        id="{id}-value-{i}"
        class="control"
        autocomplete="off"
        spellcheck="false"
        {disabled}
        aria-invalid={wrong}
        placeholder={attribute.type === "String.Array" ? '["a", "b"]' : ""}
        bind:value={attribute.value}
      />
      {#if wrong}<span class="bad" role="status">{t(attribute.type === "Number" ? "message.type.noNumber" : "message.type.noArray")}</span>{/if}
    </label>
  </div>
{/each}
{#if draft.attributes.length < mostAttributes}
  <button type="button" class="add" {disabled} onclick={() => draft.attributes.push({ name: "", type: "String", value: "" })}><Icon name="plus" size={13} />{t("message.attribute.add")}</button>
{/if}

<style>
  .pair {
    display: flex;
    gap: 10px;
  }
  label {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }
  .type {
    flex: none;
  }
  .bad {
    color: var(--bad);
  }
  .add {
    align-self: flex-start;
    padding: 0;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
  }
</style>
