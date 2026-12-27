<script lang="ts">
  import { Service, type Image, type Repository } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr";
  import { State } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import ConfirmDialog from "../lib/ConfirmDialog.svelte";
  import { dateTime } from "../lib/format";
  import Icon from "../lib/Icon.svelte";
  import { preferences, t } from "../lib/preferences.svelte";
  import { stages } from "../lib/stages.svelte";
  import { shortDigest, tagsOf } from "./images";

  /** Asks before an image is deleted. Go refuses that while a stage runs it. */
  let { stage, repository, image, ondeleted, onclose }: { stage: Stage; repository: Repository; image: Image; ondeleted: () => void; onclose: () => void } = $props();

  const unknown = $derived(stages.views.filter((v) => v.status.state !== State.StateSignedIn).map((v) => v.stage.name));

  async function run(typed: string) {
    await Service.DeleteImage(stage.id, repository.name, image.digest, typed);
    ondeleted();
  }
</script>

<ConfirmDialog
  {stage}
  title={t("images.delete.title", { name: tagsOf(image) || shortDigest(image.digest) })}
  resource={repository.name}
  facts={[
    { label: "Repository", value: repository.name },
    { label: "Tags", value: tagsOf(image) || t("images.untagged") },
    { label: "Digest", value: shortDigest(image.digest) },
    ...(image.pushed ? [{ label: t("images.pushed"), value: dateTime(new Date(image.pushed), preferences.view.activeLanguage) }] : []),
  ]}
  note={t("images.delete.note")}
  action={t("images.delete.confirm")}
  danger
  {run}
  {onclose}
>
  {#snippet children()}
    <p>{t("images.delete.check")}</p>
    {#if image.index}<p>{t("images.delete.index")}</p>{/if}
    {#if unknown.length}
      <p class="warn"><Icon name="warning" size={13} /><span>{t("images.delete.unknown", { stages: unknown.join(", ") })}</span></p>
    {/if}
  {/snippet}
</ConfirmDialog>

<style>
  .warn {
    display: flex;
    align-items: baseline;
    gap: 6px;
    color: var(--warn);
  }
</style>
