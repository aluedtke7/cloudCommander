<script lang="ts">
  import { onDestroy, untrack } from "svelte";
  import { Service, type Definition, type DefinitionUse } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { dateTime, nameOf, roleOf } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Pill from "../lib/Pill.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import { usersOf, type User } from "./definitions";
  import DefinitionJson from "./DefinitionJson.svelte";
  import { revisionsToOffer, size } from "./tasks";

  const navigation = useNavigation();
  /** Shows the latest revision of a task definition, what uses it, and the other revisions. */
  let { stage, family, json }: { stage: Stage; family: string; /** The revision to show as JSON, or empty for the latest one. */ json?: string } = $props();

  /** The app lists no more, see maxRevisions in Go. */
  const mostRevisions = 100;
  const definition = new Loader<Definition>();
  const revisions = new Loader<string[] | null>();
  const uses = new Loader<DefinitionUse[] | null>();
  function load(fresh: boolean) {
    definition.load(Service.Definition(stage.id, family), true);
    revisions.load(Service.Revisions(stage.id, family), true);
    uses.load(Service.DefinitionUses(stage.id, fresh), true);
  }
  // The parent creates a new view for every task definition.
  untrack(() => load(false));
  onDestroy(() => [definition, revisions, uses].forEach((loader) => loader.cancel()));

  const language = $derived(preferences.view.activeLanguage);
  const d = $derived(definition.value);
  const users = $derived(usersOf(family, uses.value ?? []));
  /** The names of those that use a revision. */
  const usersOfRevision = (name: string) => users.filter((u) => u.revisions.some((r) => r.definition === name)).map((u) => (u.service ? u.name : t("definitions.tasks")));

  const compare = (revision: string) => navigation.go({ stageId: stage.id, view: "definitionRevisions", family, revision });
  const showJson = (revision?: string) => navigation.go({ stageId: stage.id, view: "taskDefinition", family, ...(revision !== undefined && { json: revision }) });
  function open({ cluster, service }: User) {
    navigation.go(service ? { stageId: stage.id, view: "service", cluster, service } : { stageId: stage.id, view: "cluster", cluster });
  }
</script>

<div class="view">
  <ViewHeader {stage} title={family} resource={resourceOf({ stageId: stage.id, view: "taskDefinition", family })}>
    <Pill pressed={json === undefined} onclick={() => json !== undefined && showJson()}>{t("definitions.overview")}</Pill>
    <Pill pressed={json !== undefined} onclick={() => json === undefined && showJson("")}>JSON</Pill>
    {#snippet actions()}
      {#if d}<Button onclick={() => compare(json || d.name)}>{t("revision.title")}</Button>{/if}
      <Button disabled={definition.loading} onclick={() => load(true)} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if definition.error}<Problem error={definition.error} retry={() => load(true)} />{/if}
  {#if json !== undefined && (json || d)}
    {const shown = $derived(json || d!.name)}
    <DefinitionJson {stage} revision={shown} offered={revisionsToOffer([shown], revisions.value ?? [])} onchoose={showJson} />
  {:else if d}
    <div class="panel">
      <div class="bar"><strong>Revision {d.revision}</strong><span class="muted">{t("definitions.latest")}</span></div>
      <dl>
        <dt>{t("definitions.registered")}</dt>
        <dd title={d.registeredBy}>{d.registered ? t("revision.registered", { time: dateTime(new Date(d.registered), language), by: roleOf(d.registeredBy) || "–" }) : "–"}</dd>
        <dt>{t("tasks.size")}</dt>
        <dd>{size(d.cpu, d.memory, language) || "–"}</dd>
        <dt>{t("service.launchType")}</dt>
        <dd>{[d.launchTypes?.join(", "), d.platform].filter(Boolean).join(" · ") || "–"}</dd>
        <dt>{t("definitions.network")}</dt>
        <dd>{d.networkMode || "–"}</dd>
        <dt title={t("definitions.taskRole.note")}>{t("definitions.taskRole")}</dt>
        <dd title={d.taskRole}>{d.taskRole ? nameOf(d.taskRole) : "–"}</dd>
        <dt title={t("definitions.executionRole.note")}>{t("definitions.executionRole")}</dt>
        <dd title={d.executionRole}>{d.executionRole ? nameOf(d.executionRole) : "–"}</dd>
      </dl>
    </div>
    <div class="panel">
      <div class="bar"><strong>{t("definitions.containers")}</strong><span class="muted">{number(d.containers?.length ?? 0)}</span></div>
      <table>
        <thead>
          <tr>
            <th class="name">{t("clusters.name")}</th>
            <th>Image</th>
            <th class="ports">Ports</th>
          </tr>
        </thead>
        <tbody>
          {#each d.containers ?? [] as c (c.name)}
            <tr>
              <td title={c.name}><strong>{c.name}</strong>{#if !c.essential}&nbsp;<span class="muted" title={t("definitions.optional.note")}>{t("definitions.optional")}</span>{/if}</td>
              <td class="image" title={c.image}><code>{c.image}</code></td>
              <td title={c.ports?.join("\n")}>{c.ports?.join(", ") || "–"}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="panel">
      <div class="bar"><strong>{t("definitions.users")}</strong></div>
      {#if uses.error}
        <Problem error={uses.error} retry={() => load(true)} />
      {:else if !uses.value}
        <p class="muted" role="status">{t("list.loading")}</p>
      {:else if users.length}
        <table>
          <thead>
            <tr>
              <th>Service</th>
              <th>Cluster</th>
              <th>Revision</th>
              <th class="number">{t("clusters.running")}</th>
            </tr>
          </thead>
          <tbody>
            {#each users as user (`${user.cluster}|${user.service}|${user.name}`)}
              <tr>
                <td title={user.name}><button type="button" class="link" onclick={() => open(user)}><Icon name="box" size={13} /><span>{user.service ? user.name : t("definitions.tasks")}</span></button></td>
                <td title={nameOf(user.cluster)}>{nameOf(user.cluster)}</td>
                <td>{user.revisions.map((r) => r.definition.split(":")[1]).join(", ")}</td>
                <td class="number">{number(user.tasks)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
        <p class="muted note">{t("definitions.users.note")}</p>
      {:else}
        <p class="muted">{t("definitions.unused")} {t("definitions.users.note")}</p>
      {/if}
    </div>
    <div class="panel">
      <div class="bar"><strong>{t("definitions.revisions")}</strong>{#if revisions.value}<span class="muted">{t(revisions.value.length < mostRevisions ? "definitions.revisions.active" : "definitions.revisions.latest", { count: number(revisions.value.length) })}</span>{/if}</div>
      {#if revisions.error}
        <Problem error={revisions.error} retry={() => load(true)} />
      {:else if !revisions.value}
        <p class="muted" role="status">{t("list.loading")}</p>
      {:else}
        <div class="scroll revisions">
          <table>
            <tbody>
              {#each revisions.value as revision (revision)}
                <tr>
                  <td class="name"><strong>{revision}</strong></td>
                  <td title={usersOfRevision(revision).join("\n")}>{usersOfRevision(revision).join(", ")}</td>
                  <td class="json"><button type="button" class="link" aria-label={t("definitions.json", { name: revision })} onclick={() => showJson(revision)}>JSON</button></td>
                  <td class="compare"><button type="button" class="link" aria-label={t("definitions.compare.revision", { name: revision })} onclick={() => compare(revision)}>{t("definitions.compare")}</button></td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  {:else if !definition.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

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
  .note {
    font-size: var(--note-size);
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
  .name {
    width: 28%;
  }
  .ports {
    width: 96px;
  }
  .number {
    width: 110px;
    padding-right: 10px;
    text-align: right;
  }
  .revisions {
    max-height: 260px;
  }
  .json {
    width: 50px;
  }
  .compare {
    width: 100px;
  }
  /* The tag at the end tells more than the registry. */
  .image {
    height: auto;
    padding-top: 6px;
    padding-bottom: 6px;
    white-space: normal;
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  code {
    font-size: 12px;
  }
  .link {
    max-width: 100%;
    color: var(--accent);
    font-weight: 500;
  }
  .link span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
