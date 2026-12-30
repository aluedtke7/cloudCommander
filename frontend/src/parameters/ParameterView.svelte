<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service, type Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { contentMenu } from "../lib/contentMenu.svelte";
  import { dateTime, roleOf } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { Revealed } from "../lib/revealed.svelte";
  import { resourceOf } from "../lib/routes";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { usePane } from "../lib/workspace.svelte";
  import Uses from "../uses/Uses.svelte";
  import { usersOf } from "../uses/uses";
  import { changes } from "./changes.svelte";
  import { parameterContent } from "./content";
  import ParameterDialogs from "./ParameterDialogs.svelte";
  import { taskGroups } from "./uses";

  const { navigation } = usePane();
  let { stage, name }: { stage: Stage; name: string } = $props();

  // The parent creates a new view for every parameter.
  const details = new Polled(
    () => Service.Details(stage.id, name),
    () => changes.pause(false),
  );
  const revealed = new Revealed<number, string>();
  untrack(() => details.refresh());
  onDestroy(() => {
    details.stop();
    revealed.hide();
  });

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(details.value);
  const p = $derived(d?.parameter);
  const value = $derived(p && valueOf(p));

  function valueOf(version: Version): string | undefined {
    return version.secret ? revealed.valueOf(version.number) : (version.value ?? undefined);
  }

  let uses = $state<Uses>();
  function refresh() {
    details.refresh();
    uses?.refresh();
  }

  const changeable = $derived(stage.protection !== Protection.ProtectionReadOnly);
  /** What the user is asked about: a new value, the deletion, or a version to restore. */
  let asking = $state.raw<"change" | "delete" | Version>();
  let deleted = $state(false);
  function changed() {
    revealed.hide(); // it was the old one
    changes.add(); // this view also looks again
  }
  function gone() {
    details.stop();
    revealed.hide();
    changes.add();
    deleted = true;
  }
  // Another view has changed one of them.
  let seen = changes.count;
  $effect(() => {
    if (changes.count === seen) return;
    seen = changes.count;
    untrack(() => deleted || refresh());
  });

  let asked = 0;
  function reveal(version: number) {
    asked = version;
    revealed.show(version, Service.Reveal(stage.id, name, version));
  }

  let valuePanel = $state<HTMLElement>();
  /** Chooses the menu for the version below the pointer, or else for the current one. */
  function offerMenu(e: MouseEvent & { currentTarget: HTMLElement }) {
    const at = e.target as Element;
    // A dialog has fields to type in, and their usual menu can paste.
    if (at.closest("dialog")) return e.currentTarget.style.removeProperty("--custom-contextmenu");
    const row = at.closest<HTMLElement>("[data-version]")?.dataset.version;
    const version = (row && d?.versions?.find((v) => v.number === Number(row))) || p;
    const onValue = !!row || !!valuePanel?.contains(at);
    contentMenu.offer(e, version && !deleted ? parameterContent(stage.id, name, version.number) : undefined, version && onValue ? valueOf(version) : undefined);
  }

  let copied = $state("");
  async function copy(text: string) {
    await Clipboard.SetText(text);
    copied = text;
  }
</script>

<!-- The button above the value opens the same window for the keyboard. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="view" onmousedown={contentMenu.rememberSelection} oncontextmenu={offerMenu}>
  <ViewHeader {stage} title={name} resource={resourceOf({ stageId: stage.id, view: "parameter", parameter: name })}>
    {#snippet actions()}
      {#if p && changeable && !deleted}
        <Button onclick={() => (asking = "change")}>{t("parameter.change.action")}</Button>
        <Button danger onclick={() => (asking = "delete")}>{t("parameter.delete.action")}</Button>
      {/if}
      <Button disabled={details.loading || deleted} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if deleted}
    <p role="status">{t("parameter.deleted")}</p>
    <div><Button onclick={() => navigation.go({ stageId: stage.id, view: "parameters" })}>Parameter Store</Button></div>
  {:else}
    {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
    {#if revealed.error}<Problem error={revealed.error} title={t("parameter.show.failed")} retry={() => reveal(asked)} />{/if}
    {#if d && p}
      <div class="panel" bind:this={valuePanel}>
        <div class="bar">
          <strong>{t("parameter.value")}</strong>
          <span class="muted">{t("parameter.version.of", { number: number(p.number) })} · {p.type}{#if p.secret && value !== undefined}, {t("parameter.hides", { seconds: number(revealed.left) })}{/if}</span>
          <span class="space"></span>
          <Button aria-label={t("menu.showContent")} title={t("menu.showContent")} onclick={() => (contentMenu.opened = parameterContent(stage.id, name, p.number))}><Icon name="document" /></Button>
          {#if value !== undefined}<Button onclick={() => copy(value)}>{t(copied === value ? "parameter.copied" : "parameter.copy")}</Button>{/if}
          {#if p.secret}
            {#if value === undefined}
              <Button disabled={revealed.reading !== undefined} title={t("parameter.show.note")} onclick={() => reveal(p.number)}><Icon name="eye" />{t("parameter.show")}</Button>
            {:else}
              <Button onclick={() => revealed.hide()}>{t("parameter.hide")}</Button>
            {/if}
          {/if}
        </div>
        {#if value !== undefined}
          <pre>{value}</pre>
        {:else if p.secret}
          <p class="muted">{t("parameter.hidden")}</p>
        {:else}
          <p class="muted" title={d.valueError}>{t("service.unreadable")}{#if d.valueError}: {d.valueError}{/if}</p>
        {/if}
      </div>
      <Uses
        bind:this={uses}
        {stage}
        load={(fresh) => Service.Uses(stage.id, p.name, d.arn, fresh)}
        groupsOf={(tasks) => taskGroups(tasks, p, d.versions ?? [])}
      />
      <div class="panel">
        <div class="bar">
          <strong>{t("parameter.history")}</strong>
          {#if !d.versionsError}<span class="muted">{t("parameter.history.count", { count: number(d.versions?.length ?? 0) })}</span>{/if}
        </div>
        {#if d.versionsError}
          <p class="muted">{t("service.unreadable")}: {d.versionsError}</p>
        {:else}
          <div class="scroll history">
            <table>
              <thead>
                <tr>
                  <th class="version">{t("parameter.version")}</th>
                  <th>{t("parameter.value")}</th>
                  <th class="changed">{t("parameter.changed")}</th>
                  <th class="by">{t("parameter.changedBy")}</th>
                  {#if changeable}<th class="restore"><span class="hidden">{t("parameter.restore.confirm")}</span></th>{/if}
                </tr>
              </thead>
              <tbody>
                {#each d.versions ?? [] as v (v.number)}
                  {const text = $derived(valueOf(v))}
                  <tr data-version={v.number}>
                    <td>{number(v.number)}{#if v.number === p.number}&nbsp;<span class="muted">{t("parameter.current")}</span>{/if}</td>
                    <td title={text}>
                      {#if text !== undefined}
                        <code>{text}</code>
                      {:else}
                        <button type="button" class="link" disabled={revealed.reading !== undefined} title={t("parameter.show.note")} aria-label={t("parameter.show.version", { number: number(v.number) })} onclick={() => reveal(v.number)}>{t("parameter.show")}</button>
                      {/if}
                    </td>
                    <td>{v.changed ? dateTime(new Date(v.changed), language) : "–"}</td>
                    <td class="muted" title={v.changedBy}>{roleOf(v.changedBy) || "–"}</td>
                    {#if changeable}
                      <td>
                        {#if v.number !== p.number}<button type="button" class="link" aria-label={t("parameter.restore.version", { number: number(v.number) })} onclick={() => (asking = v)}>{t("parameter.restore.action")}</button>{/if}
                      </td>
                    {/if}
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </div>
      <div class="panel">
        <div class="bar"><strong>{t("parameter.details")}</strong></div>
        <dl>
          <dt>{t("parameter.description")}</dt>
          <dd>{d.description || "–"}</dd>
          <dt>{t("parameter.tier")}</dt>
          <dd>{d.tier || "–"}</dd>
          <dt>{t("parameter.dataType")}</dt>
          <dd>{d.dataType || "–"}</dd>
          {#if d.kmsKey}
            <dt>{t("parameter.key")}</dt>
            <dd>{d.kmsKey}</dd>
          {/if}
          <dt>{t("parameter.tags")}</dt>
          <dd>
            {#each d.tags ?? [] as tag (tag.key)}
              <div>{tag.key}: {tag.value}</div>
            {:else}
              <span class="muted" title={d.tagsError}>{d.tagsError ? t("service.unreadable") : "–"}</span>
            {/each}
          </dd>
        </dl>
      </div>
    {:else if !details.error}
      <p role="status">{t("list.loading")}</p>
    {/if}
  {/if}
</div>
{#if asking && p}
  <ParameterDialogs
    {stage}
    parameter={p}
    {value}
    users={uses?.users(asking === "delete") ?? usersOf(undefined, false)}
    asking={typeof asking === "string" ? asking : { version: asking, value: valueOf(asking) }}
    onchange={changed}
    ondelete={gone}
    onclose={() => (asking = undefined)}
  />
{/if}

<style>
  .view {
    overflow: auto;
  }
  .panel {
    flex: none;
  }
  .panel > p {
    padding: 10px 14px;
    overflow-wrap: anywhere;
  }
  .space {
    flex: 1;
  }
  pre {
    max-height: 240px;
    margin: 0;
    padding: 10px 14px;
    overflow: auto;
    font-size: 13px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  .history {
    max-height: 320px;
  }
  .version {
    width: 92px;
  }
  .changed {
    width: 130px;
  }
  .by {
    width: 20%;
  }
  .restore {
    width: 118px;
  }
  .hidden {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  code {
    font-size: 12px;
    user-select: text;
    -webkit-user-select: text;
  }
  .link {
    color: var(--accent);
    font-weight: 500;
  }
  dl {
    margin: 0;
    padding: 10px 14px;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 5px 14px;
    user-select: text;
    -webkit-user-select: text;
  }
  dt {
    color: var(--muted);
  }
  dd {
    min-width: 0;
    margin: 0;
    overflow-wrap: anywhere;
  }
</style>
