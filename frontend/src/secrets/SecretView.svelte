<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service as Functions, type Details as FunctionDetails } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
  import { Service, type Value, type Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { contentMenu } from "../lib/contentMenu.svelte";
  import { dateTime, nameOf, secretName } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { Revealed } from "../lib/revealed.svelte";
  import { resourceOf } from "../lib/routes";
  import { stages } from "../lib/stages.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import Warning from "../lib/Warning.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import Uses from "../uses/Uses.svelte";
  import { usersOf } from "../uses/uses";
  import { changes } from "./changes.svelte";
  import SecretDialogs from "./SecretDialogs.svelte";
  import { secretContent } from "./content";
  import { fieldsOf, rotationProblem } from "./secrets";
  import { accessedText, intervalText } from "./texts";
  import { taskGroups } from "./uses";

  const navigation = useNavigation();
  let { stage, arn }: { stage: Stage; arn: string } = $props();

  // The parent creates a new view for every secret.
  const details = new Polled(
    () => Service.Details(stage.id, arn),
    (value) => changes.pause(!!value && rotationProblem(value, stages.now) === "running"),
  );
  const revealed = new Revealed<string, Value>();
  untrack(() => details.refresh());
  const rotating = new Loader<FunctionDetails>();
  onDestroy(() => {
    details.stop();
    rotating.cancel();
    revealed.hide();
  });

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(details.value);
  const s = $derived(d?.secret);
  const problem = $derived(d && rotationProblem(d, stages.now));
  const current = $derived(d?.versions?.find((v) => v.stages?.includes("AWSCURRENT")));
  const shown = $derived(revealed.shown);
  const shownVersion = $derived(d?.versions?.find((v) => v.id === shown?.version));
  const fields = $derived(shown && !shown.value.binary ? fieldsOf(shown.value.text) : undefined);

  let uses = $state<Uses>();
  function refresh() {
    details.refresh();
    uses?.refresh();
  }

  /** What the user is asked about. */
  let asking = $state<"change" | "rotate" | "delete" | "restore">();
  const changeable = $derived(stage.protection !== Protection.ProtectionReadOnly);
  function changed() {
    revealed.hide(); // it was the old one
    changes.add(); // this view also looks again
  }
  // Another view may have changed it.
  let seen = changes.count;
  $effect(() => {
    if (changes.count === seen) return;
    seen = changes.count;
    untrack(refresh);
  });

  /** Opens the log of the function that rotates. Only the function knows which log group it writes to. */
  async function openLog() {
    await rotating.load(Functions.Details(stage.id, s!.rotation.function));
    const group = rotating.value?.function.logGroup;
    if (group) navigation.go({ stageId: stage.id, view: "logGroup", group });
  }

  /** The names of the fields that the user has uncovered. */
  let uncovered = $state.raw<string[]>([]);
  let asked: Version | undefined;
  function reveal(version: Version) {
    asked = version;
    uncovered = [];
    copied = "";
    revealed.show(version.id, Service.Reveal(stage.id, arn, version.id));
  }

  /** What was copied last: the name of a field, or a mark for the whole value. */
  let copied = $state("");
  const whole = "|whole";
  async function copy(text: string, what: string) {
    await Clipboard.SetText(text);
    copied = what;
  }

  const labelOf = (v: Version | undefined) => v?.stages?.join(", ") || v?.id || "";
  const contentOf = (v: Version) => secretContent(stage.id, arn, v.id, labelOf(v));
  /** The version whose value the first panel is about. */
  const valued = $derived(s?.deleted ? undefined : (shownVersion ?? current));
  /** Chooses the menu for what is below the pointer: a field, a version, or else the value. */
  function offerMenu(e: MouseEvent & { currentTarget: HTMLElement }) {
    const at = e.target as Element;
    // A dialog has fields to type in, and their usual menu can paste.
    if (at.closest("dialog")) return e.currentTarget.style.removeProperty("--custom-contextmenu");
    const { field, version } = at.closest<HTMLElement>("[data-field], [data-version]")?.dataset ?? {};
    const chosen = s?.deleted ? undefined : (d?.versions?.find((v) => v.id === version) ?? valued);
    const inValue = !!valuePanel?.contains(at);
    contentMenu.offer(e, chosen && contentOf(chosen), inValue ? (fields?.find((f) => f.name === field)?.value ?? shown?.value.text) : undefined);
  }
  let valuePanel = $state<HTMLElement>();
  const isCopy = $derived(!!s?.primaryRegion && s.primaryRegion !== stage.region);
</script>

<!-- The button above the value opens the same window for the keyboard. -->
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="view" onmousedown={contentMenu.rememberSelection} oncontextmenu={offerMenu}>
  <ViewHeader {stage} title={secretName(arn)} resource={resourceOf({ stageId: stage.id, view: "secret", secret: arn })}>
    {#snippet actions()}
      {#if d && s && changeable}
        {#if s.deleted}
          <Button onclick={() => (asking = "restore")}>{t("secret.restore.action")}</Button>
        {:else if !isCopy}
          <!-- What a service of AWS manages, only that service may change. -->
          {#if !s.owner}<Button onclick={() => (asking = "change")}>{t("parameter.change.action")}</Button>{/if}
          {#if s.rotation.enabled}<Button disabled={problem === "running"} onclick={() => (asking = "rotate")}>{t("secret.rotate.action")}</Button>{/if}
          {#if !s.owner}
            <Button danger disabled={!!d.replicas?.length} title={d.replicas?.length ? t("secret.delete.replicas") : undefined} onclick={() => (asking = "delete")}>{t("parameter.delete.action")}</Button>
          {/if}
        {/if}
      {/if}
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if revealed.error}<Problem error={revealed.error} title={t("parameter.show.failed")} retry={() => asked && reveal(asked)} />{/if}
  {#if rotating.error}<Problem error={rotating.error} title={t("secret.log.failed")} retry={openLog} />{/if}
  {#snippet log()}
    <button type="button" class="link" disabled={rotating.loading} onclick={openLog}>{t("secret.log")}</button>
  {/snippet}
  {#if d && s}
    {#if s.deleted}
      <Warning>{t("secret.deleted.note")}</Warning>
    {:else if problem === "running"}
      <p class="running" role="status"><Icon name="swap" size={14} />{t("secret.rotating")}</p>
    {:else if problem}
      <Warning>{t(problem === "stuck" ? "secret.stuck" : "secret.overdue.note")}{#if s.rotation.function}&nbsp;{@render log()}{/if}</Warning>
    {/if}
    <div class="panel" bind:this={valuePanel}>
      <div class="bar">
        <strong>{t("parameter.value")}</strong>
        {#if shown}<span class="muted">{labelOf(shownVersion)}, {t("parameter.hides", { seconds: number(revealed.left) })}</span>{/if}
        <span class="space"></span>
        {#if valued}<Button aria-label={t("menu.showContent")} title={t("menu.showContent")} onclick={() => (contentMenu.opened = contentOf(valued))}><Icon name="document" /></Button>{/if}
        {#if shown}
          <Button onclick={() => copy(shown.value.text, whole)}>{t(copied === whole ? "parameter.copied" : fields ? "secret.copy.all" : "parameter.copy")}</Button>
          <Button onclick={() => revealed.hide()}>{t("parameter.hide")}</Button>
        {:else if current && !s.deleted}
          <Button disabled={revealed.reading !== undefined} title={t("parameter.show.note")} onclick={() => reveal(current)}><Icon name="eye" />{t("parameter.show")}</Button>
        {/if}
      </div>
      {#if !shown}
        <p class="muted">{t(s.deleted ? "service.unreadable" : "secret.hidden")}</p>
      {:else if fields}
        <table>
          <tbody>
            {#each fields as { name, value, harmless } (name)}
              {const open = $derived(harmless || uncovered.includes(name))}
              <tr data-field={name}>
                <td class="name" title={name}><strong>{name}</strong></td>
                <td class="content">{#if open}<code>{value}</code>{:else}<span class="muted" aria-label={t("parameter.hidden")}>••••••••</span>{/if}</td>
                <td class="tools">
                  {#if !open}<button type="button" class="link" aria-label={t("secret.show.field", { name })} onclick={() => (uncovered = [...uncovered, name])}>{t("parameter.show")}</button>{/if}
                  <button type="button" class="link" aria-label={t("secret.copy.field", { name })} onclick={() => copy(value, name)}>{t(copied === name ? "parameter.copied" : "parameter.copy")}</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {:else}
        {#if shown.value.binary}<p class="muted">{t("secret.binary")}</p>{/if}
        <pre>{shown.value.text}</pre>
      {/if}
    </div>
    <Uses
      bind:this={uses}
      {stage}
      load={(fresh) => Service.Uses(stage.id, s.name, s.arn, fresh)}
      groupsOf={(tasks) => taskGroups(tasks, d)}
      canRedeploy={!s.deleted}
    />
    <div class="panel">
      <div class="bar"><strong>{t("secret.versions")}</strong></div>
      {#if d.versionsError}<p class="muted">{t("secret.versions.undated", { error: d.versionsError })}</p>{/if}
      {#if d.versions?.length}
        <table>
          <thead>
            <tr>
              <th>{t("parameter.version")}</th>
              <th class="date">{t("queue.created")}</th>
              <th class="date">{t("secret.accessed")}</th>
              <th class="show"></th>
            </tr>
          </thead>
          <tbody>
            {#each d.versions as v (v.id)}
              <tr data-version={v.id}>
                <td title={v.id}><strong>{labelOf(v)}</strong>{#if v.unfinished}&nbsp;<span class="muted">{t("secret.unfinished")}</span>{/if}</td>
                <td>{v.created ? dateTime(new Date(v.created), language) : "–"}</td>
                <td>{d.versionsError ? "–" : accessedText(v.accessed)}</td>
                <td>
                  {#if !s.deleted && v.id !== shown?.version}
                    <button type="button" class="link" disabled={revealed.reading !== undefined} title={t("parameter.show.note")} aria-label={t("secret.show.version", { name: labelOf(v) })} onclick={() => reveal(v)}>{t("parameter.show")}</button>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {:else}
        <p class="muted">{t("secret.versions.none")}</p>
      {/if}
    </div>
    <div class="panel">
      <div class="bar"><strong>{t("secret.rotation")}</strong></div>
      <dl>
        <dt>{t("secret.interval")}</dt>
        <dd title={s.rotation.schedule}>{intervalText(s.rotation)}{#if s.rotation.enabled && s.rotation.window}, {t("secret.window", { time: s.rotation.window })}{/if}</dd>
        {#if s.rotation.enabled}
          <dt>{t("secret.next")}</dt>
          <dd>{s.rotation.next ? t("secret.next.until", { time: dateTime(new Date(s.rotation.next), language) }) : "–"}</dd>
        {/if}
        {#if s.rotation.last}
          <dt>{t("secret.last")}</dt>
          <dd>{dateTime(new Date(s.rotation.last), language)}</dd>
        {/if}
        {#if s.rotation.function}
          <dt>{t("kind.function")}</dt>
          <dd><button type="button" class="link" onclick={() => navigation.go({ stageId: stage.id, view: "function", function: s.rotation.function })}>{nameOf(s.rotation.function)}</button> · {@render log()}</dd>
        {/if}
      </dl>
    </div>
    <div class="panel">
      <div class="bar"><strong>{t("parameter.details")}</strong></div>
      <dl>
        <dt>{t("parameter.description")}</dt>
        <dd>{s.description || "–"}</dd>
        {#if s.owner}
          <dt>{t("secret.owner")}</dt>
          <dd>{s.owner}</dd>
        {/if}
        <dt>{t("parameter.changed")}</dt>
        <dd>{s.changed ? dateTime(new Date(s.changed), language) : "–"}</dd>
        <dt>{t("secret.accessed")}</dt>
        <dd>{accessedText(s.accessed)}</dd>
        <dt>{t("queue.created")}</dt>
        <dd>{s.created ? dateTime(new Date(s.created), language) : "–"}</dd>
        <dt>{t("parameter.key")}</dt>
        <dd>{s.kmsKey || "aws/secretsmanager"}</dd>
        {#if isCopy}
          <dt>{t("secret.primary")}</dt>
          <dd>{s.primaryRegion}</dd>
        {/if}
        {#if d.replicas?.length}
          <dt>{t("secret.replicas")}</dt>
          <dd>
            {#each d.replicas as replica (replica.region)}<div title={replica.message}>{replica.region}, {replica.status}</div>{/each}
          </dd>
        {/if}
        <dt>{t("parameter.tags")}</dt>
        <dd>
          {#each d.tags ?? [] as tag (tag.key)}<div>{tag.key}: {tag.value}</div>{:else}<span class="muted">–</span>{/each}
        </dd>
      </dl>
    </div>
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>
{#if asking && d}
  <SecretDialogs
    {stage}
    details={d}
    shown={current && revealed.valueOf(current.id)}
    users={uses?.users(asking === "delete") ?? usersOf(undefined, false)}
    {asking}
    onchange={changed}
    onclose={() => (asking = undefined)}
  />
{/if}

<style>
  .view {
    overflow: auto;
  }
  .running {
    flex: none;
    padding: 9px 12px;
    display: flex;
    align-items: center;
    gap: 9px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--selected);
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
  .name {
    width: 26%;
  }
  .content {
    height: auto;
    padding-top: 6px;
    padding-bottom: 6px;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .tools {
    width: 142px;
    padding-right: 10px;
    text-align: right;
  }
  .tools .link + .link {
    margin-left: 10px;
  }
  .date {
    width: 21%;
  }
  .show {
    width: 70px;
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
  code {
    font-size: 12px;
    white-space: pre-wrap;
    user-select: text;
    -webkit-user-select: text;
  }
  .link {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--accent);
    font-weight: 500;
    text-align: left;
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
