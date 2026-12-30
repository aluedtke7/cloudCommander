<script lang="ts">
  import { Dialogs } from "@wailsio/runtime";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import { Service as SignIns, State } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import { Method, Protection, type Stage } from "../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "./lib/Button.svelte";
  import ColorPicker from "./lib/ColorPicker.svelte";
  import { errorText } from "./lib/format";
  import Group from "./lib/Group.svelte";
  import type { Key } from "./lib/i18n";
  import Icon from "./lib/Icon.svelte";
  import { t } from "./lib/preferences.svelte";
  import { regionOptions } from "./lib/regions";
  import Row from "./lib/Row.svelte";
  import SignIn from "./lib/SignIn.svelte";
  import { stages } from "./lib/stages.svelte";
  import StageStatus from "./lib/StageStatus.svelte";
  import StageTag from "./lib/StageTag.svelte";

  let {
    drafts,
    onchange,
    selected = $bindable(),
  }: {
    /** Changes that are not saved yet, by stage ID. */
    drafts: Record<string, Stage>;
    onchange: (stage: Stage) => void;
    selected: string;
  } = $props();

  const view = $derived(stages.views.find((v) => v.stage.id === selected) ?? stages.views[0]);
  const stage = $derived(view && (drafts[view.stage.id] ?? view.stage));
  let roles = $state.raw<string[]>([]);
  let error = $state("");

  const signedIn = $derived(view?.status.state === State.StateSignedIn);
  const login = $derived(view?.stage.login);
  $effect(() => {
    roles = [];
    if (!signedIn || login?.method !== Method.MethodSSO) return;
    let stale = false;
    const call = SignIns.Roles(login.startUrl!, login.ssoRegion!, view.stage.accountId);
    call.then((r) => stale || (roles = r ?? [])).catch(() => {}); // the current role stays selectable
    return () => (stale = true);
  });

  const protections = [
    [Protection.ProtectionReadOnly, "readonly"],
    [Protection.ProtectionConfirm, "confirm"],
    [Protection.ProtectionType, "type"],
  ] as const;

  async function remove() {
    const { id, name } = view.stage;
    const [yes, no] = [t("stage.remove.confirm"), t("button.cancel")];
    const answer = await Dialogs.Question({
      Title: t("stage.remove.title", { name }),
      Message: t("stage.remove.text"),
      Buttons: [{ Label: yes }, { Label: no, IsDefault: true, IsCancel: true }],
    });
    if (answer !== yes) return;
    error = "";
    try {
      await SignIns.Remove(id);
    } catch (e) {
      error = t("stage.removeFailed", { error: errorText(e) });
    }
  }
</script>

<div class="columns">
  <div class="list">
    {#each stages.views as v (v.stage.id)}
      <button
        type="button"
        class="card"
        aria-current={v.stage.id === view.stage.id && "true"}
        onclick={() => (selected = v.stage.id)}
      >
        <StageTag stage={drafts[v.stage.id] ?? v.stage} />
        <span>{t(`method.${v.stage.login.method}` as Key)}</span>
        <StageStatus status={v.status} />
      </button>
    {:else}
      <p>{t("shell.noStages")}</p>
    {/each}
    <div><Button onclick={() => Windows.OpenAddStage()}><Icon name="plus" />{t("stage.add")}</Button></div>
  </div>

  {#if stage}
    <div class="form">
      <Group title={t("stage.stage")}>
        <Row label={t("stage.name")} for="name">
          <input
            id="name"
            class="control"
            maxlength="30"
            value={stage.name}
            onchange={(e) => onchange({ ...stage, name: e.currentTarget.value })}
          />
        </Row>
        <Row label={t("stage.color")}>
          <ColorPicker value={stage.color} onchange={(color) => onchange({ ...stage, color })} />
        </Row>
        <Row label={t("stage.region")} for="region">
          <select
            id="region"
            class="control"
            value={stage.region}
            onchange={(e) => onchange({ ...stage, region: e.currentTarget.value })}
          >
            {#each regionOptions(stage.region) as [code, label] (code)}<option value={code}>{label}</option>{/each}
          </select>
        </Row>
      </Group>

      <Group title={t("stage.login")}>
        <Row label={t("stage.method")}><span>{t(`method.${stage.login.method}` as Key)}</span></Row>
        {#if stage.login.method === Method.MethodSSO}
          <Row label={t("stage.role")} for="role">
            <select
              id="role"
              class="control"
              value={stage.login.roleName}
              onchange={(e) => onchange({ ...stage, login: { ...stage.login, roleName: e.currentTarget.value } })}
            >
              {#each new Set([stage.login.roleName!, ...roles]) as role (role)}<option>{role}</option>{/each}
            </select>
          </Row>
        {:else if stage.login.profile}
          <Row label={t("stage.profile")}><span class="value">{stage.login.profile}</span></Row>
        {/if}
        {#if stage.login.roleArn}
          <Row label={t("stage.roleArn")}><span class="value">{stage.login.roleArn}</span></Row>
        {/if}
        {#if stage.login.accessKeyId}
          <Row label={t("stage.accessKeyId")}><span class="value">{stage.login.accessKeyId}</span></Row>
        {/if}
        <div class="signin">
          <StageStatus status={view.status} />
          {#key view.stage.id}<SignIn {view} />{/key}
        </div>
        {#if view.status.error}<p class="error">{view.status.error}</p>{/if}
      </Group>

      <Group title={t("stage.protection")}>
        <div class="options" role="radiogroup" aria-label={t("stage.protection")}>
          {#each protections as [protection, key] (protection)}
            <div>
              <input
                type="radio"
                name="protection"
                id="protection-{key}"
                aria-describedby="protection-{key}-note"
                checked={stage.protection === protection}
                onchange={() => onchange({ ...stage, protection })}
              />
              <div>
                <label for="protection-{key}">{t(`protection.${key}`)}</label>
                <p id="protection-{key}-note">{t(`protection.${key}.note`)}</p>
              </div>
            </div>
          {/each}
        </div>
      </Group>
      <Group title="Parameter Store">
        <div>
          <Row label={t("stage.pathName")} for="path-name">
            <input
              id="path-name"
              class="control"
              autocorrect="off"
              autocapitalize="off"
              spellcheck="false"
              aria-describedby="path-name-note"
              value={stage.pathName ?? ""}
              onchange={(e) => onchange({ ...stage, pathName: e.currentTarget.value })}
            />
          </Row>
          <p id="path-name-note" class="note">{t("stage.pathName.note")}</p>
        </div>
      </Group>
      <div><Button danger onclick={remove}>{t("stage.remove")}</Button></div>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
    </div>
  {/if}
</div>

<style>
  .columns {
    display: flex;
    align-items: flex-start;
    gap: 18px;
  }
  .list {
    width: 232px;
    flex: none;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .card {
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 6px;
    border: 1px solid var(--line);
    border-radius: var(--radius);
    background: var(--bg);
    text-align: left;
  }
  .card[aria-current="true"] {
    border-color: var(--accent);
    background: var(--selected);
  }
  .card > span,
  p {
    color: var(--muted);
  }
  .form {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .control {
    width: 230px;
  }
  .value {
    min-width: 0;
    overflow-wrap: anywhere;
    text-align: right;
    user-select: text;
    -webkit-user-select: text;
  }
  .signin {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .error {
    color: var(--bad);
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
  .options {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .options > div {
    display: flex;
    gap: 9px;
  }
  .note {
    margin-top: 6px;
  }
  .note,
  .options p {
    font-size: var(--note-size);
  }
  .options input {
    margin: 3px 0 0;
    accent-color: var(--accent);
  }
</style>
