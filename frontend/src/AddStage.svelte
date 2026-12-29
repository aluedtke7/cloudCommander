<script lang="ts">
  import { System } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import { Method } from "../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "./lib/Button.svelte";
  import ColorPicker from "./lib/ColorPicker.svelte";
  import { accountId } from "./lib/format";
  import Group from "./lib/Group.svelte";
  import Icon from "./lib/Icon.svelte";
  import { preferences, t } from "./lib/preferences.svelte";
  import { withKeys } from "./lib/shortcuts";
  import { regionOptions } from "./lib/regions";
  import Row from "./lib/Row.svelte";
  import { signInProblem } from "./lib/signInProblem";
  import { stages } from "./lib/stages.svelte";
  import MethodList from "./MethodList.svelte";
  import { NewStage } from "./newStage.svelte";

  const mac = $derived(preferences.view.activeStyle === "macos");
  const form = new NewStage(stages.views.map((v) => v.stage));
  onDestroy(() => form.cancel());

  async function add() {
    if (await form.add()) Windows.CloseAddStage();
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && Windows.CloseAddStage()} />

{#snippet regionSelect(id: string, value: string, onchange: (region: string) => void)}
  <select {id} class="control" {value} onchange={(e) => onchange(e.currentTarget.value)}>
    {#each regionOptions(value) as [code, label] (code)}<option value={code}>{label}</option>{/each}
  </select>
{/snippet}
{#snippet profileSelect()}
  <select id="profile" class="control" value={form.profile} onchange={(e) => form.chooseProfile(e.currentTarget.value)}>
    {#each form.profiles as { name } (name)}<option>{name}</option>{/each}
  </select>
{/snippet}

<form
  class={["window", { mac, native: mac && System.IsMac() }]}
  onsubmit={(e) => {
    e.preventDefault();
    if (form.complete && !form.adding) add();
  }}
>
  <MethodList method={form.method} onchange={(m) => form.chooseMethod(m)} />
  <div class="main">
    <h1 class={{ titlebar: System.IsMac() }}>{t("addStage.title")}</h1>
    <div class="fields">
      {#if form.method === Method.MethodSSO}
        <Group title={t("addStage.step1")}>
          <Row label={t("addStage.startUrl")} for="startUrl">
            <input
              id="startUrl"
              class="control"
              type="url"
              spellcheck="false"
              placeholder="https://example.awsapps.com/start"
              bind:value={form.startUrl}
              oninput={() => form.changeSession()}
            />
          </Row>
          <Row label={t("addStage.ssoRegion")} for="ssoRegion">
            {@render regionSelect("ssoRegion", form.ssoRegion, (r) => {
              form.ssoRegion = r;
              form.changeSession();
            })}
          </Row>
          <div class="signin">
            {#if form.browser}
              <span role="status">{t("signin.waiting")}</span>
              <Button onclick={() => form.cancelBrowser()}>{t("button.cancel")}</Button>
            {:else}
              <span class={{ ok: form.accounts }}>
                <Icon name={form.accounts ? "ok" : "key"} size={12} />{t(form.accounts ? "signin.signedIn" : "signin.signedOut")}
              </span>
              <Button primary={!form.accounts} disabled={!form.startUrl.trim()} onclick={() => form.signIn()}>
                <Icon name="window" />{t(form.accounts ? "signin.again" : "signin.browser")}
              </Button>
            {/if}
          </div>
        </Group>
        <Group title={t("addStage.step2")}>
          <Row label={t("addStage.account")} for="account">
            <select
              id="account"
              class="control"
              disabled={!form.accounts}
              value={form.account}
              onchange={(e) => form.selectAccount(e.currentTarget.value)}
            >
              <option value="" disabled>{form.accounts ? t("addStage.choose") : ""}</option>
              {#each form.accounts ?? [] as a (a.id)}<option value={a.id}>{a.name} ({accountId(a.id)})</option>{/each}
            </select>
          </Row>
          <Row label={t("stage.role")} for="role">
            <select id="role" class="control" disabled={!form.roles.length} bind:value={form.role}>
              <option value="" disabled>{form.roles.length ? t("addStage.choose") : ""}</option>
              {#each form.roles as r (r)}<option>{r}</option>{/each}
            </select>
          </Row>
          <Row label={t("stage.region")} for="region">
            {@render regionSelect("region", form.region, (r) => (form.region = r))}
          </Row>
        </Group>
      {:else}
        <Group title={t(`method.${form.method}` as "method.sso")}>
          {#if form.method === Method.MethodProfile}
            <Row label={t("stage.profile")} for="profile">{@render profileSelect()}</Row>
          {:else if form.method === Method.MethodRole}
            <Row label={t("addStage.baseProfile")} for="profile">{@render profileSelect()}</Row>
            <Row label={t("stage.roleArn")} for="roleArn">
              <input
                id="roleArn"
                class="control code"
                spellcheck="false"
                placeholder="arn:aws:iam::444455556666:role/Deploy"
                bind:value={form.roleArn}
              />
            </Row>
            <Row label={t("addStage.mfa")} for="mfaSerial">
              <input
                id="mfaSerial"
                class="control code"
                spellcheck="false"
                placeholder="arn:aws:iam::111122223333:mfa/name"
                bind:value={form.mfaSerial}
              />
            </Row>
          {:else}
            <Row label={t("stage.accessKeyId")} for="accessKeyId">
              <input
                id="accessKeyId"
                class="control code"
                spellcheck="false"
                autocomplete="off"
                bind:value={form.accessKeyId}
              />
            </Row>
            <Row label={t("addStage.secret")} for="secret">
              <input id="secret" class="control code" type="password" autocomplete="off" bind:value={form.secret} />
            </Row>
          {/if}
          {#if form.needsCode}
            <Row label={t("signin.code")} for="code">
              <input
                id="code"
                class="control"
                inputmode="numeric"
                autocomplete="off"
                maxlength="6"
                placeholder={t("signin.code.hint")}
                bind:value={form.code}
              />
            </Row>
          {/if}
          <Row label={t("stage.region")} for="region">
            {@render regionSelect("region", form.region, (r) => (form.region = r))}
          </Row>
          {#if form.method === Method.MethodKey}
            <p class="warning"><strong>{t("addStage.keyWarning")}</strong><br />{t("addStage.keyWarning.text")}</p>
          {:else}
            <p>{t(form.profiles.length ? "addStage.profileNote" : "addStage.noProfiles")}</p>
          {/if}
        </Group>
      {/if}
      <Group title={t(form.method === Method.MethodSSO ? "addStage.step3" : "addStage.display")}>
        <Row label={t("stage.name")} for="name">
          <input id="name" class="control" maxlength="30" placeholder={t("addStage.name.hint")} bind:value={form.name} />
        </Row>
        <Row label={t("stage.color")}><ColorPicker value={form.color} onchange={(c) => (form.color = c)} /></Row>
      </Group>
    </div>
    <footer>
      <p class="error" role="alert">{form.error && signInProblem(form.error)}</p>
      <Button title={withKeys(t("button.cancel"), "cancel")} onclick={() => Windows.CloseAddStage()}>{t("button.cancel")}</Button>
      <Button type="submit" primary disabled={!form.complete || form.adding}>
        {t(form.adding ? "addStage.checking" : "addStage.title")}
      </Button>
    </footer>
  </div>
</form>

<style>
  .window {
    height: 100%;
    display: flex;
    background: var(--panel);
  }
  .native {
    background: transparent;
  }
  .titlebar {
    height: 52px;
    flex: none;
    --wails-draggable: drag;
  }
  .main {
    flex: 1;
    min-width: 0;
    padding: 14px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .mac .main {
    padding: 0 20px 20px;
    background: var(--content);
  }
  h1 {
    display: flex;
    align-items: center;
    font-size: 17px;
  }
  .fields {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 12px;
    overflow: auto;
  }
  p {
    color: var(--muted);
  }
  .control {
    width: 290px;
  }
  .code {
    font-family: ui-monospace, "SF Mono", Consolas, monospace;
    font-size: 11.5px;
  }
  .signin {
    min-height: var(--control-height);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .signin span {
    display: flex;
    align-items: center;
    gap: 5px;
    color: var(--muted);
    font-weight: 600;
  }
  .signin .ok {
    color: var(--ok);
  }
  .warning {
    padding: 9px 11px;
    border-radius: var(--radius);
    background: var(--warn-bg);
    color: var(--text);
  }
  /* It has a background of its own, so it is no row like the others. */
  .mac .fields .warning {
    margin: 4px 0 12px;
    border: 0;
  }
  .warning strong {
    color: var(--warn);
  }
  footer {
    flex: none;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .error {
    flex: 1;
    min-width: 0;
    max-height: 54px;
    overflow: auto;
    color: var(--bad);
    overflow-wrap: anywhere;
    user-select: text;
    -webkit-user-select: text;
  }
</style>
