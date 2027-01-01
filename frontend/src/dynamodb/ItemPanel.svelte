<script lang="ts">
  import type { CancellablePromise } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import { Service, type Details } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import { routeOfAddress } from "../lib/arns";
  import Button from "../lib/Button.svelte";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import JsonWindow from "../lib/JsonWindow.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import ItemDialog from "./ItemDialog.svelte";
  import StreamWarning from "./StreamWarning.svelte";
  import { expiryOf, itemJson, keyOf, keyText, lineOf, partsOf, titleOfItem, typeOf, typeText, type Attributes, type Value } from "./items";

  /** Shows an item with the types of its values. */
  let {
    stage,
    item,
    details,
    partial,
    oncomplete,
    ondelete,
  }: {
    stage: Stage;
    item: Attributes;
    details: Details;
    /** Whether an index has returned it that may not have all attributes. */
    partial: boolean;
    /** Gets the whole item, after it was read or changed. */
    oncomplete: (text: string) => void;
    ondelete: () => void;
  } = $props();

  const { navigation } = usePane();
  const language = $derived(preferences.view.activeLanguage);
  const key = $derived(keyOf(item, details));
  const title = $derived(titleOfItem(item, details));
  let showsJson = $state(false);
  /** The lists and maps that are open, by their path. */
  let open = $state.raw<string[]>([]);
  const toggle = (path: string) => (open = open.includes(path) ? open.filter((p) => p !== path) : [...open, path]);

  const whole = new Loader<string>();
  onDestroy(() => whole.cancel());
  async function complete() {
    const request: CancellablePromise<string> = Service.Item(stage.id, details.table.name, JSON.stringify(key));
    await whole.load(request);
    if (whole.value !== undefined) oncomplete(whole.value);
  }

  /** What the user is asked about. */
  let asking = $state<"change" | "delete">();
  const changeable = $derived(stage.protection !== Protection.ProtectionReadOnly);
  /** Changes depend on all attributes, so that they can tell whether the item is still the same. */
  async function ask(what: "change" | "delete") {
    if (partial) await complete();
    if (!whole.error) asking = what;
  }
  async function remove(typed: string) {
    await Service.DeleteItem(stage.id, details.table.name, typed, JSON.stringify(item));
    ondelete();
  }

  /** More text makes the window slow. The JSON has all of it. */
  const longest = 2000;
  const shortened = (text: string) => (text.length > longest ? `${text.slice(0, longest)}…` : text);

  const expiryText = (name: string, value: Value) => {
    const at = name === details.expiry ? expiryOf(value) : undefined;
    return at && t(at.getTime() < Date.now() ? "items.expired" : "items.expires", { time: dateTime(at, language) });
  };
</script>

{#snippet rows(attributes: [string, Value][], parent: string, depth: number)}
  {#each attributes as [name, value] (name)}
    {const path = $derived(`${parent}/${name}`)}
    {const parts = $derived(partsOf(value))}
    {const isOpen = $derived(open.includes(path))}
    <tr>
      <td style:padding-left="{10 + depth * 16}px" title={name}>
        {#if parts?.length}
          <button type="button" aria-expanded={isOpen} onclick={() => toggle(path)}><Icon name={isOpen ? "down" : "right"} size={11} />{name}</button>
        {:else}<strong>{name}</strong>{/if}
      </td>
      <td class="muted">{typeText(typeOf(value))}</td>
      <td class="value">
        {#if parts}
          <span class="muted">{t("items.parts", { count: number(parts.length) })}</span>
        {:else}
          {const text = $derived(lineOf(value))}
          {const route = $derived("S" in value ? routeOfAddress(value.S, stage) : undefined)}
          {const expiry = $derived(depth ? undefined : expiryText(name, value))}
          {#if route}<button type="button" class="link" onclick={() => navigation.go(route)}>{text}</button>{:else}{shortened(text)}{/if}
          {#if expiry}<div class="muted">{expiry}</div>{/if}
        {/if}
      </td>
    </tr>
    {#if parts && isOpen}{@render rows(parts, path, depth + 1)}{/if}
  {/each}
{/snippet}

<div class="panel">
  <div class="bar">
    <strong class="title" {title}>{title}</strong>
    {#if partial}<Button disabled={whole.loading} title={t("items.partial")} onclick={complete}>{t("items.whole")}</Button>{/if}
    <Button onclick={() => (showsJson = true)}>JSON</Button>
    {#if changeable}
      <Button disabled={whole.loading} onclick={() => ask("change")}>{t("items.change")}</Button>
      <Button danger disabled={whole.loading} onclick={() => ask("delete")}>{t("items.delete")}</Button>
    {/if}
  </div>
  {#if whole.error}<Problem error={whole.error} retry={complete} />{/if}
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <th class="name">{t("items.attribute")}</th>
          <th class="type">{t("items.type")}</th>
          <th>{t("items.value")}</th>
        </tr>
      </thead>
      <tbody>{@render rows(Object.entries(item), "", 0)}</tbody>
    </table>
  </div>
</div>
{#if asking === "change"}
  <ItemDialog {stage} {details} {item} onchange={oncomplete} onclose={() => (asking = undefined)} />
{:else if asking === "delete"}
  <ConfirmDialog
    {stage}
    title={t("items.delete.title", { name: title })}
    resource={details.table.name}
    facts={[{ label: t("items.in.table"), value: details.table.name }, { label: t("table.keys"), value: keyText(key) }]}
    note={t("items.delete.note")}
    action={t("items.delete.confirm")}
    danger
    run={remove}
    onclose={() => (asking = undefined)}
  >
    <StreamWarning {details} />
  </ConfirmDialog>
{/if}
{#if showsJson}
  <JsonWindow id={title} {title} subtitle={details.table.name} text={itemJson(item)} onclose={() => (showsJson = false)} />
{/if}

<style>
  .title {
    min-width: 0;
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .name {
    width: 34%;
  }
  .type {
    width: 68px;
  }
  .panel td {
    height: auto;
    padding-top: 6px;
    padding-bottom: 6px;
    vertical-align: top;
  }
  .panel td.value {
    padding-right: 10px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  .panel td .link {
    display: inline;
    color: var(--accent);
    font-weight: 500;
    text-align: left;
    overflow-wrap: anywhere;
  }
</style>
