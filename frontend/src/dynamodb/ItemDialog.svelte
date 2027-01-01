<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Details, type Draft } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { t } from "../lib/preferences.svelte";
  import { changedText, emptyItem, itemJson, keyOf, keyProblem, keyText, titleOfItem, typedJson, type Attributes, type Value } from "./items";
  import StreamWarning from "./StreamWarning.svelte";

  /** Asks for a new item, or for the new content of one, and shows what differs. */
  let {
    stage,
    details,
    item,
    onchange,
    onclose,
  }: {
    stage: Stage;
    details: Details;
    /** The item to change, with all of its attributes. Without one, the user writes a new one. */
    item?: Attributes;
    /** Gets what was written, in the JSON of DynamoDB. */
    onchange: (text: string) => void;
    onclose: () => void;
  } = $props();

  const id = $props.id();
  // What the user has seen when the dialog opened, and the table as it was then.
  const [old, d] = untrack(() => [item, details]);
  const before = JSON.stringify(old ?? emptyItem(d));

  let typed = $state(false);
  /** Tells the types that usual JSON does not have: those of the old item, or of what the user has written with types. */
  let known = $state(before);
  let text = $state(itemJson(old ?? emptyItem(d)));
  const draft = new Loader<Draft>();
  // Go reads the text, because JavaScript would round its numbers.
  $effect(() => {
    const request = Service.ReadDraft(text, typed, before, known);
    untrack(() => draft.load(request, true));
  });
  onDestroy(() => draft.cancel());

  const read = $derived(draft.error ? undefined : draft.value);
  const written = $derived(read && (JSON.parse(read.item) as Attributes));
  const problem = $derived(written ? keyProblem(written, d, old) : "");
  const changes = $derived((old && read?.changes) || []);
  const valid = $derived(!draft.loading && !!written && !problem && (!old || changes.length > 0));

  /** Writes the same item in the other form. */
  function switchTypes() {
    if (!written || draft.loading) return;
    if (typed) known = read!.item;
    text = typed ? itemJson(written) : typedJson(written);
    typed = !typed;
  }

  const valueIn = (json: string) => (json ? (JSON.parse(json) as Value) : undefined);

  async function run(name: string) {
    const content = read!.item;
    if (old) onchange(await Service.ChangeItem(stage.id, d.table.name, name, before, content));
    else {
      await Service.CreateItem(stage.id, d.table.name, name, content);
      onchange(content);
    }
  }
</script>

<ConfirmDialog
  {stage}
  wide
  title={old ? t("items.change.title", { name: titleOfItem(old, d) }) : t("items.create.title")}
  resource={d.table.name}
  facts={[{ label: t("items.in.table"), value: d.table.name }, ...(old ? [{ label: t("table.keys"), value: keyText(keyOf(old, d)) }] : [])]}
  note={t(old ? "items.change.note" : "items.create.note")}
  action={t(old ? "items.change.confirm" : "items.create.confirm")}
  {valid}
  {run}
  {onclose}
>
  {#snippet children(running)}
    <div class="head">
      <label for="{id}-text">{t("items.content")}</label>
      <label class="types" title={t("items.typed.note")}>
        <input type="checkbox" checked={typed} disabled={running || !written || draft.loading} onchange={switchTypes} />{t("items.typed")}
      </label>
    </div>
    <textarea id="{id}-text" rows="8" spellcheck="false" autocapitalize="off" autocomplete="off" disabled={running} aria-invalid={!!draft.error || !!problem} aria-describedby="{id}-problem" bind:value={text}></textarea>
    <p id="{id}-problem" class={["problem", { bad: draft.error || problem }]} role="status">
      {#if draft.error}{t("items.content.invalid", { error: draft.error })}{:else if problem}{problem}{:else if old && read && !changes.length}{t("items.change.none")}{/if}
    </p>
    {#if changes.length}
      <div class="changes">
        <table>
          <thead><tr><th>{t("items.attribute")}</th><th>{t("items.before")}</th><th>{t("items.after")}</th></tr></thead>
          <tbody>
            {#each changes as change (change.name)}
              {const [was, will] = $derived(changedText(valueIn(change.before), valueIn(change.after)))}
              <tr><th scope="row" title={change.name}>{change.name}</th><td title={was}>{was}</td><td title={will}><strong>{will}</strong></td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    <StreamWarning details={d} />
  {/snippet}
</ConfirmDialog>

<style>
  .head {
    margin-bottom: -6px;
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 4px 12px;
  }
  .types {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  textarea {
    min-height: 80px;
    max-height: 40vh;
    padding: 8px 10px;
    resize: vertical;
    border: 1px solid var(--line);
    border-radius: min(var(--radius), 8px);
    background: var(--field);
    color: var(--text);
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.5;
  }
  textarea[aria-invalid="true"] {
    border-color: var(--bad);
  }
  .problem {
    min-height: 1.45em; /* or the dialog would jump while the user types */
    margin-top: -6px;
    color: var(--muted);
    font-size: var(--note-size);
    overflow-wrap: anywhere;
  }
  .problem.bad {
    color: var(--bad);
  }
  .changes {
    max-height: 130px;
    flex: none;
    overflow: auto;
    border: 1px solid var(--line);
    border-radius: var(--radius);
  }
  table {
    width: 100%;
    border-spacing: 0;
    table-layout: fixed;
  }
  th,
  td {
    padding: 6px 10px;
    overflow: hidden;
    border-bottom: 1px solid var(--line);
    text-align: left;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  tbody tr:last-child > * {
    border-bottom: 0;
  }
  thead th {
    position: sticky;
    top: 0;
    background: var(--panel);
    color: var(--muted);
    font-size: 11px;
    font-weight: 600;
  }
  thead th:first-child {
    width: 28%;
  }
</style>
