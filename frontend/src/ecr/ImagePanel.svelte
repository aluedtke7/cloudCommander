<script lang="ts">
  import { Browser, Clipboard } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { Service, UseKind, type Findings, type Image, type Placement, type Repository } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr";
  import { Protection, type Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { bytes } from "../lib/format";
  import type { Key } from "../lib/i18n";
  import Icon from "../lib/Icon.svelte";
  import { Loader } from "../lib/loader.svelte";
  import { number } from "../lib/localized";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import StageTag from "../lib/StageTag.svelte";
  import { useNavigation } from "../lib/workspace.svelte";
  import { addressOf, comesFrom, hasResult, routeOfUse, severityLook, shortDigest, tagsOf, type ImageScan } from "./images";
  import DeleteImageDialog from "./DeleteImageDialog.svelte";
  import ScanLabel from "./ScanLabel.svelte";
  import Toned from "./Toned.svelte";

  /** An image and its vulnerabilities. The parent creates a new one for every image. */
  let {
    stage,
    repository,
    image,
    result,
    running,
    ondeleted,
    onclose,
  }: {
    stage: Stage;
    repository: Repository;
    image: Image;
    /** What the scan has found, once it is known. */
    result: ImageScan | undefined;
    /** What the stages run of the repository. */
    running: (Placement & { stage: Stage })[];
    ondeleted: () => void;
    onclose: () => void;
  } = $props();

  const navigation = useNavigation();
  const uses = $derived(
    running.flatMap((p) => (p.versions ?? []).filter((v) => v.digest === image.digest).flatMap((v) => (v.uses ?? []).map((use) => ({ stage: p.stage, use })))),
  );
  /** Go checks this again, and looks closer. */
  const needed = $derived(uses.some(({ use }) => comesFrom(repository, use)));
  /** Whether the user is asked about deleting the image. */
  let deleting = $state(false);
  /** More rows at once make the window slow. */
  const step = 300;
  let limit = $state(step);
  const findings = new Loader<Findings>();
  const load = () => findings.load(Service.Findings(stage.id, repository.name, image.digest), true);
  untrack(load);
  onDestroy(() => findings.cancel());
  /** Changes when AWS has scanned the image again, or has finished with it. */
  const version = $derived(result?.scan ? JSON.stringify(result.scan) : "");
  let seen = "";
  $effect(() => {
    if (!version) return;
    if (seen && seen !== version) untrack(load);
    seen = version;
  });

  const all = $derived(findings.value?.findings ?? []);
  const address = $derived(addressOf(repository, image));
  let copied = $state(false);
  async function copy() {
    await Clipboard.SetText(address);
    copied = true;
  }
  /** The address comes from AWS, but only web pages may open. */
  const isPage = (url: string) => /^https?:\/\//.test(url);
</script>

<div class="panel">
  <div class="bar">
    <strong title={tagsOf(image) || image.digest}>{tagsOf(image) || t("images.untagged")}</strong>
    <code title={image.digest}>{shortDigest(image.digest)}</code>
    <span class="muted">{bytes(image.size, preferences.view.activeLanguage)}</span>
    <ScanLabel scan={result?.scan} error={result?.error} />
    <span class="end"></span>
    <Button title={address} onclick={copy}>{t(copied ? "data.copied" : "images.copy")}</Button>
    {#if stage.protection !== Protection.ProtectionReadOnly}
      <Button danger disabled={needed} title={needed ? t("images.delete.used") : undefined} onclick={() => (deleting = true)}>{t("images.delete.action")}</Button>
    {/if}
    <Button onclick={onclose} aria-label={t("images.close")} title={t("images.close")}><Icon name="cross" /></Button>
  </div>
  {#if findings.error}<Problem error={findings.error} retry={load} />{/if}
  <div class="scroll">
    {#if uses.length}
      <table class="uses">
        <thead>
          <tr>
            <th>{t("placement.running")}</th>
            <th class="stage">Stage</th>
            <th class="state">{t("placement.state")}</th>
          </tr>
        </thead>
        <tbody>
          {#each uses as { stage: user, use }, i (i)}
            <tr>
              <td title={use.name}>
                <button type="button" class="link" onclick={() => navigation.go(routeOfUse(user.id, use))}>
                  <Icon name={use.kind === UseKind.UseFunction ? "lambda" : "box"} size={13} />{use.name}
                </button>
              </td>
              <td><StageTag stage={user} brief /></td>
              <td>{use.kind === UseKind.UseFunction ? (use.aliases?.length ? `Alias ${use.aliases.join(", ")}` : "$LATEST") : t(use.tasks === 1 ? "placement.task" : "placement.tasks", { count: number(use.tasks) })}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
    {#if image.index}<p>{t("images.index.note")}</p>{/if}
    {#if all.length}
      <table>
        <thead>
          <tr>
            <th class="severity">{t("findings.severity")}</th>
            <th>{t("findings.package")}</th>
            <th class="fixed">{t("findings.fixed")}</th>
            <th class="id">{t("findings.id")}</th>
          </tr>
        </thead>
        <tbody>
          {#each all.slice(0, limit) as f, i (i)}
            {const look = $derived(severityLook(f.severity))}
            {const packages = $derived((f.packages ?? []).map((p) => `${p.name} ${p.version}`.trim()).join(", "))}
            {const fixes = $derived([...new Set((f.packages ?? []).map((p) => p.fixed).filter(Boolean))].join(", "))}
            <tr>
              <td><Toned tone={look.tone} icon={look.icon} text={look.key ? t(look.key as Key) : f.severity} /></td>
              <td title={packages}>{packages || "–"}</td>
              <td title={fixes || t("findings.fixed.unknown")}>{fixes || "–"}</td>
              <td title={f.id}>
                {#if isPage(f.url)}
                  <button type="button" class="link" title={f.url} onclick={() => Browser.OpenURL(f.url)}>{f.id}</button>
                {:else}
                  {f.id}
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
      {#if all.length > limit}
        <p><Button onclick={() => (limit += step)}>{t("list.more")}</Button></p>
      {:else if findings.value?.more}
        <p>{t("findings.limited")}</p>
      {/if}
    {:else if findings.loading}
      <p role="status">{t("list.loading")}</p>
    {:else if findings.value}
      <p>{t(result?.scan && hasResult(result.scan) ? "findings.none" : "findings.noScan")}</p>
      {#if result?.scan?.reason}<p>{result.scan.reason}</p>{/if}
    {/if}
  </div>
</div>

{#if deleting}<DeleteImageDialog {stage} {repository} {image} {ondeleted} onclose={() => (deleting = false)} />{/if}

<style>
  .panel {
    min-width: 0;
  }
  .bar strong {
    max-width: 40%;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .end {
    flex: 1;
  }
  code {
    font-family: var(--mono);
    font-size: 12px;
  }
  .stage {
    width: 24%;
  }
  .state {
    width: 30%;
  }
  .severity {
    width: 100px;
  }
  .fixed {
    width: 24%;
  }
  .id {
    width: 150px;
  }
  .panel td .link {
    color: var(--accent);
    font-weight: 500;
  }
  /* Next to the list, the button to close it needs the room. The list has the digest as a hint. */
  @container (width < 760px) {
    code {
      display: none;
    }
  }
</style>
