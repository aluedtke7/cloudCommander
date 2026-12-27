<script lang="ts">
  import { Clipboard } from "@wailsio/runtime";
  import { onDestroy, untrack } from "svelte";
  import { ImageKind, Service, type Image, type Placement } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "../lib/Button.svelte";
  import { bytes, dateTime, repositoryName } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { number } from "../lib/localized";
  import Pill from "../lib/Pill.svelte";
  import { Polled } from "../lib/polled.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import Problem from "../lib/Problem.svelte";
  import { resourceOf } from "../lib/routes";
  import { RowDetails } from "../lib/rowDetails.svelte";
  import { follow, neighbour, RowCursor, rowKeys } from "../lib/rowKeys.svelte";
  import { signedInStages } from "../lib/stages.svelte";
  import StageTag from "../lib/StageTag.svelte";
  import ViewHeader from "../lib/ViewHeader.svelte";
  import { VisibleRows } from "../lib/visibleRows";
  import { filterOf } from "./filter";
  import ImagePanel from "./ImagePanel.svelte";
  import { shortDigest, tagsOf, versionName, type ImageScan } from "./images";
  import Lag from "./Lag.svelte";
  import ScanLabel from "./ScanLabel.svelte";

  let { stage, repository: arn }: { stage: Stage; repository: string } = $props();

  /** More rows at once make the window slow. */
  const batch = 500;
  let limit = $state(batch);

  // The parent creates a new view for every repository.
  // svelte-ignore state_referenced_locally
  const name = repositoryName(arn);
  // svelte-ignore state_referenced_locally
  const filter = filterOf(stage.id);
  const scans = new RowDetails<Image, ImageScan>(
    (i) => i.digest,
    (i) => Service.Scan(stage.id, name, i.digest).then((scan) => ({ scan })),
    (error) => ({ error }),
  );
  const rows = new VisibleRows(scans);
  const details = new Polled(() => Service.Details(stage.id, name), () => 60_000);
  const users = $derived(signedInStages());
  /** Go remembers what runs in the stages, because that takes many requests. */
  let since = new Date(Date.now() - 300_000);
  const placements = new Polled<Placement[] | null>(
    () => {
      if (placements.updated) since = new Date();
      return Service.Placements(stage.id, details.value!.repository, users.map((s) => s.id), since.toISOString());
    },
    () => 300_000,
  );
  const cursor = new RowCursor();
  untrack(() => {
    filter.load();
    details.refresh();
  });
  onDestroy(() => {
    details.stop();
    placements.stop();
    scans.stop();
    rows.stop();
    cursor.stop();
  });

  const userIds = $derived(users.map((s) => s.id).join());
  const known = $derived(!!details.value);
  $effect(() => {
    void userIds;
    if (known) untrack(() => placements.refresh());
  });
  /** What runs in the stages, with the stage. */
  const running = $derived(
    (placements.value ?? []).flatMap((p) => {
      const user = users.find((s) => s.id === p.stageId);
      return user ? [{ ...p, stage: user, versions: p.versions ?? [] }] : [];
    }),
  );
  const usersOf = (i: Image) => running.filter((p) => p.versions.some((v) => v.digest === i.digest));
  /** Some uses may be missing. */
  const incomplete = $derived([placements.error, ...running.map((p) => p.error && `${p.stage.name}: ${p.error}`)].filter(Boolean).join("\n"));

  const language = $derived(preferences.view.activeLanguage);
  const all = $derived(details.value?.images ?? []);
  function isOfKind(i: Image, kind: ImageKind): boolean {
    if (kind === ImageKind.ImagesUsed) return usersOf(i).length > 0;
    return i.attached === (kind === ImageKind.ImagesAttached) && (kind !== ImageKind.ImagesUntagged || !i.tags?.length);
  }
  const countOf = (kind: ImageKind) => all.filter((i) => isOfKind(i, kind)).length;
  const kind = $derived(filter.value?.images ?? ImageKind.ImagesAll);
  /** All of them, and the kinds there are or that the user has chosen. */
  const kinds = $derived([ImageKind.ImagesAll, ImageKind.ImagesUsed, ImageKind.ImagesUntagged, ImageKind.ImagesAttached].filter((k) => k === ImageKind.ImagesAll || k === kind || countOf(k)));
  let search = $state("");
  const query = $derived(search.trim().toLowerCase());
  const visible = $derived(all.filter((i) => isOfKind(i, kind) && [i.digest, ...(i.tags ?? [])].some((text) => text.toLowerCase().includes(query))));
  const shown = $derived(visible.slice(0, limit));

  /** The digest of the image whose vulnerabilities are shown. */
  let selected = $state("");
  const chosen = $derived(all.find((i) => i.digest === selected));
  /** The digest of the marked image. Its vulnerabilities are read once the key rests. */
  const marked = $derived(cursor.pending || selected);

  function step(direction: 1 | -1) {
    const next = neighbour(shown, shown.find((i) => i.digest === marked), direction);
    if (next) cursor.moveTo(next.digest, () => (selected = next.digest));
  }

  function toggle({ digest }: Image) {
    cursor.stop();
    selected = selected === digest ? "" : digest;
  }

  function refresh() {
    details.refresh();
    scans.refresh();
    if (details.value) placements.refresh();
  }

  function afterDeletion() {
    selected = "";
    refresh();
  }

  let copied = $state(false);
  async function copy() {
    await Clipboard.SetText(details.value!.repository.uri);
    copied = true;
  }
</script>

<div class="view">
  <ViewHeader {stage} title={name} resource={resourceOf({ stageId: stage.id, view: "repository", repository: arn })}>
    {#snippet actions()}
      <Button disabled={!details.value} title={details.value?.repository.uri} onclick={copy}>{t(copied ? "data.copied" : "images.copy")}</Button>
      <Button disabled={details.loading} onclick={refresh} aria-label={t("list.refresh")} title={t("list.refresh")}><Icon name="refresh" /></Button>
    {/snippet}
  </ViewHeader>
  {#if details.error}<Problem error={details.error} retry={() => details.refresh()} />{/if}
  {#if filter.error}<Problem error={filter.error} retry={() => filter.change({})} />{/if}
  {#if details.value && filter.value}
    {#if running.some((p) => p.versions.length) || incomplete}
      <div class="running">
        {#each running as { stage: user, stageId, versions } (stageId)}
          <span class="stage">
            <StageTag stage={user} brief />
            {#each versions as v, i (i)}
              <button type="button" disabled={!v.digest} title={v.digest || undefined} onclick={() => (selected = v.digest)}>{versionName(v)}</button>
              <Lag version={v} />
            {:else}
              <span class="muted">{t("placement.none")}</span>
            {/each}
          </span>
        {/each}
        {#if incomplete}<span class="warn" title={incomplete}><Icon name="warning" size={12} />{t("placement.incomplete")}</span>{/if}
      </div>
    {/if}
    <div class="panel images">
      <div class="bar">
        <strong>Images</strong>
        {#each kinds as k (k)}
          <Pill pressed={kind === k} onclick={() => filter.change({ images: k })}>{t(`images.kind.${k as "all"}`)} {number(countOf(k))}</Pill>
        {/each}
        <input class="control search" type="search" autocorrect="off" spellcheck="false" placeholder={t("images.search")} aria-label={t("images.search")} bind:value={search} />
      </div>
      <div class="scroll" {@attach rowKeys(`images|${stage.id}|${arn}`, step)}>
        <table>
          <thead>
            <tr>
              <th>Tags</th>
              <th class="digest wide">Digest</th>
              <th class="users">{t("placement.running")}</th>
              <th class="pushed">{t("images.pushed")}</th>
              <th class="scan">{t("images.scan")}</th>
              <th class="number size wide">{t("images.size")}</th>
            </tr>
          </thead>
          <tbody>
            {#each shown as i (i.digest)}
              {const result = $derived(scans.of(i))}
              <tr class={{ selected: i.digest === marked }} onclick={() => toggle(i)} {@attach rows.watch(i)} {@attach i.digest === marked && follow}>
                <td title={tagsOf(i) || i.digest}>
                  <button type="button" aria-pressed={i.digest === marked}>
                    {#if i.tags?.length}<span>{tagsOf(i)}</span>{:else}<span class="muted">{t("images.untagged")}</span>{/if}
                    {#if i.index}<small class="muted" title={t("images.index.note")}>{t("images.index")}</small>{/if}
                  </button>
                </td>
                <td class="mono wide" title={i.digest}>{shortDigest(i.digest)}</td>
                <td><span class="tags">{#each usersOf(i) as p (p.stageId)}<StageTag stage={p.stage} brief />{:else}<span class="muted">{placements.value ? "–" : "…"}</span>{/each}</span></td>
                <td>{i.pushed ? dateTime(new Date(i.pushed), language) : ""}</td>
                <td><ScanLabel scan={result?.scan} error={result?.error} /></td>
                <td class="number wide">{bytes(i.size, language)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if visible.length > limit}
          <p><Button onclick={() => (limit += batch)}>{t("list.more")}</Button></p>
        {:else if !visible.length}
          <p>{t(all.length ? "list.noMatch" : "images.none")}</p>
        {/if}
      </div>
    </div>
    {#if chosen}
      {#key chosen.digest}
        <div class="chosen"><ImagePanel {stage} repository={details.value.repository} image={chosen} result={scans.of(chosen)} {running} ondeleted={afterDeletion} onclose={() => (selected = "")} /></div>
      {/key}
    {/if}
  {:else if !details.error}
    <p role="status">{t("list.loading")}</p>
  {/if}
</div>

<style>
  .view {
    container-type: inline-size;
  }
  .images,
  .chosen {
    flex: 1 1 0;
    min-height: 180px;
  }
  .chosen {
    display: flex;
  }
  .running {
    flex: none;
    padding: 7px 10px;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 18px;
    border: 1px solid var(--line);
    border-radius: var(--radius-panel);
    background: var(--panel);
  }
  .stage,
  .tags,
  .warn {
    min-width: 0;
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .stage {
    flex-wrap: wrap;
  }
  .stage button {
    padding: 0;
    border: 0;
    background: transparent;
    font-weight: 600;
  }
  .warn {
    color: var(--warn);
  }
  .users {
    width: 130px;
  }
  .digest {
    width: 160px;
  }
  .pushed {
    width: 116px;
  }
  .scan {
    width: 190px;
  }
  .size {
    width: 88px;
  }
  .number {
    padding-right: 10px;
    text-align: right;
  }
  .mono {
    font-family: var(--mono);
    font-size: 12px;
  }
  td button {
    max-width: 100%;
  }
  td button span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  small {
    font-weight: 400;
  }
  tr.selected {
    background: var(--selected);
  }
  /* Next to the list, there is only room for the most important columns. */
  @container (width < 760px) {
    .wide {
      display: none;
    }
    .users {
      width: 96px;
    }
    .scan {
      width: 120px;
    }
  }
</style>
