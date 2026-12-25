<script lang="ts">
  import { System, type CancellablePromise } from "@wailsio/runtime";
  import { onDestroy } from "svelte";
  import { Windows } from "../bindings/github.com/aluedtke7/cloudCommander";
  import {
    Service as SignIns,
    type Account,
    type Profile,
  } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
  import { Color, Method, Protection, type Login } from "../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
  import Button from "./lib/Button.svelte";
  import ColorPicker from "./lib/ColorPicker.svelte";
  import { accountId, errorText } from "./lib/format";
  import Group from "./lib/Group.svelte";
  import Icon from "./lib/Icon.svelte";
  import { preferences, t } from "./lib/preferences.svelte";
  import { regionOptions } from "./lib/regions";
  import Row from "./lib/Row.svelte";
  import { stages } from "./lib/stages.svelte";

  const mac = $derived(preferences.view.activeStyle === "macos");
  const methods = [
    [Method.MethodSSO, "person"],
    [Method.MethodProfile, "document"],
    [Method.MethodRole, "swap"],
    [Method.MethodKey, "key"],
  ] as const;

  // Most users have one Identity Center, so start with the one in use.
  const known = stages.views.find((v) => v.stage.login.method === Method.MethodSSO)?.stage;
  let method = $state<Method>(Method.MethodSSO);
  let startUrl = $state(known?.login.startUrl ?? "");
  let ssoRegion = $state(known?.login.ssoRegion ?? "eu-central-1");
  let accounts = $state.raw<Account[] | null>(null); // null without a sign-in
  let account = $state("");
  let roles = $state.raw<string[]>([]);
  let role = $state("");
  let profiles = $state.raw<Profile[]>([]);
  let profile = $state("");
  let roleArn = $state("");
  let mfaSerial = $state("");
  let code = $state("");
  let accessKeyId = $state("");
  let secret = $state("");
  let region = $state(known?.region ?? "eu-central-1");
  let name = $state("");
  const colors = [Color.ColorTeal, Color.ColorOrange, Color.ColorBlue, Color.ColorViolet, Color.ColorGray];
  let color = $state(colors.find((c) => !stages.views.some((v) => v.stage.color === c)) ?? Color.ColorTeal);

  let browser = $state.raw<CancellablePromise<void>>();
  let adding = $state.raw<CancellablePromise<unknown>>();
  let error = $state("");
  onDestroy(() => {
    browser?.cancel();
    adding?.cancel();
  });

  const needsCode = $derived(
    (method === Method.MethodRole && !!mfaSerial.trim()) ||
      ((method === Method.MethodRole || method === Method.MethodProfile) &&
        !!profiles.find((p) => p.name === profile)?.mfa),
  );
  const complete = $derived(
    !!name.trim() &&
      (!needsCode || /^\d{6}$/.test(code)) &&
      {
        [Method.MethodSSO]: !!accounts && !!account && !!role,
        [Method.MethodProfile]: !!profile,
        [Method.MethodRole]: !!profile && !!roleArn.trim(),
        [Method.MethodKey]: !!accessKeyId.trim() && !!secret.trim(),
        [Method.$zero]: false,
      }[method],
  );

  SignIns.Profiles().then(
    (p) => {
      profiles = p ?? [];
      choose(profiles[0]?.name ?? "");
    },
    (e) => (error = errorText(e)),
  );
  if (known) loadAccounts();

  /** Selects a profile and its region. */
  function choose(name: string) {
    profile = name;
    const own = profiles.find((p) => p.name === name)?.region;
    if (own && (method === Method.MethodProfile || method === Method.MethodRole)) region = own;
  }

  function changeSession() {
    cancelBrowser();
    accounts = null;
    account = role = "";
  }

  async function loadAccounts() {
    const session = [startUrl, ssoRegion] as const;
    try {
      const found = await SignIns.Accounts(...session);
      if (session[0] !== startUrl || session[1] !== ssoRegion) return;
      accounts = found;
      if (found?.length === 1) await selectAccount(found[0].id);
    } catch (e) {
      error = errorText(e);
    }
  }

  async function selectAccount(id: string) {
    account = id;
    role = "";
    roles = [];
    try {
      const found = (await SignIns.Roles(startUrl, ssoRegion, id)) ?? [];
      if (account !== id) return;
      roles = found;
      // The user picks the role, the first one may allow far too much.
      if (found.length === 1) role = found[0];
    } catch (e) {
      error = errorText(e);
    }
  }

  async function signIn() {
    error = "";
    const call = SignIns.SignInSession(startUrl, ssoRegion);
    browser = call;
    try {
      await call;
      await loadAccounts();
    } catch (e) {
      if (browser === call) error = errorText(e);
    } finally {
      if (browser === call) browser = undefined;
    }
  }

  function cancelBrowser() {
    const call = browser;
    browser = undefined;
    call?.cancel();
  }

  function login(): Login {
    switch (method) {
      case Method.MethodSSO:
        return { method, startUrl, ssoRegion, roleName: role };
      case Method.MethodRole:
        return { method, profile, roleArn, mfaSerial };
      case Method.MethodKey:
        return { method, accessKeyId };
      default:
        return { method, profile };
    }
  }

  async function add() {
    error = "";
    const stage = {
      id: "",
      name,
      color,
      region,
      accountId: method === Method.MethodSSO ? account : "",
      protection: Protection.ProtectionType,
      login: login(),
    };
    adding = SignIns.Add(stage, method === Method.MethodKey ? secret : "", needsCode ? code : "");
    try {
      await adding;
      Windows.CloseAddStage();
    } catch (e) {
      error = errorText(e);
      code = ""; // a code works only once
    } finally {
      adding = undefined;
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && Windows.CloseAddStage()} />

{#snippet regionSelect(id: string, value: string, onchange: (region: string) => void)}
  <select {id} class="control" {value} onchange={(e) => onchange(e.currentTarget.value)}>
    {#each regionOptions(value) as [code, label] (code)}<option value={code}>{label}</option>{/each}
  </select>
{/snippet}
{#snippet profileSelect()}
  <select id="profile" class="control" value={profile} onchange={(e) => choose(e.currentTarget.value)}>
    {#each profiles as { name } (name)}<option>{name}</option>{/each}
  </select>
{/snippet}

<form
  class={["window", { mac, native: mac && System.IsMac() }]}
  onsubmit={(e) => {
    e.preventDefault();
    if (complete && !adding) add();
  }}
>
  <div class="sidebar">
    {#if System.IsMac()}<div class="titlebar"></div>{/if}
    <div role="radiogroup" aria-labelledby="methods">
      <h2 id="methods">{t("stage.login")}</h2>
      {#each methods as [m, icon] (m)}
        <label>
          <input
            type="radio"
            name="method"
            aria-describedby="method-{m}-note"
            checked={method === m}
            onchange={() => {
              method = m;
              error = "";
              choose(profile);
            }}
          />
          <Icon name={icon} size={17} />
          <span>
            {t(`method.${m}` as "method.sso")}
            <small id="method-{m}-note">{t(`method.${m}.note` as "method.sso.note")}</small>
          </span>
        </label>
      {/each}
    </div>
  </div>
  <div class="main">
    <h1 class={{ titlebar: System.IsMac() }}>{t("addStage.title")}</h1>
    <div class="fields">
      {#if method === Method.MethodSSO}
        <Group title={t("addStage.step1")}>
          <Row label={t("addStage.startUrl")} for="startUrl">
            <input
              id="startUrl"
              class="control"
              type="url"
              spellcheck="false"
              placeholder="https://example.awsapps.com/start"
              bind:value={startUrl}
              oninput={changeSession}
            />
          </Row>
          <Row label={t("addStage.ssoRegion")} for="ssoRegion">
            {@render regionSelect("ssoRegion", ssoRegion, (r) => {
              ssoRegion = r;
              changeSession();
            })}
          </Row>
          <div class="signin">
            {#if browser}
              <span role="status">{t("signin.waiting")}</span>
              <Button onclick={cancelBrowser}>{t("button.cancel")}</Button>
            {:else}
              <span class={{ ok: accounts }}>
                <Icon name={accounts ? "ok" : "key"} size={12} />{t(accounts ? "signin.signedIn" : "signin.signedOut")}
              </span>
              <Button primary={!accounts} disabled={!startUrl.trim()} onclick={signIn}>
                <Icon name="window" />{t(accounts ? "signin.again" : "signin.browser")}
              </Button>
            {/if}
          </div>
        </Group>
        <Group title={t("addStage.step2")}>
          <Row label={t("addStage.account")} for="account">
            <select
              id="account"
              class="control"
              disabled={!accounts}
              value={account}
              onchange={(e) => selectAccount(e.currentTarget.value)}
            >
              <option value="" disabled>{accounts ? t("addStage.choose") : ""}</option>
              {#each accounts ?? [] as a (a.id)}<option value={a.id}>{a.name} ({accountId(a.id)})</option>{/each}
            </select>
          </Row>
          <Row label={t("stage.role")} for="role">
            <select id="role" class="control" disabled={!roles.length} bind:value={role}>
              <option value="" disabled>{roles.length ? t("addStage.choose") : ""}</option>
              {#each roles as r (r)}<option>{r}</option>{/each}
            </select>
          </Row>
          <Row label={t("stage.region")} for="region">
            {@render regionSelect("region", region, (r) => (region = r))}
          </Row>
        </Group>
      {:else}
        <Group title={t(`method.${method}` as "method.sso")}>
          {#if method === Method.MethodProfile}
            <Row label={t("stage.profile")} for="profile">{@render profileSelect()}</Row>
          {:else if method === Method.MethodRole}
            <Row label={t("addStage.baseProfile")} for="profile">{@render profileSelect()}</Row>
            <Row label={t("stage.roleArn")} for="roleArn">
              <input
                id="roleArn"
                class="control code"
                spellcheck="false"
                placeholder="arn:aws:iam::444455556666:role/Deploy"
                bind:value={roleArn}
              />
            </Row>
            <Row label={t("addStage.mfa")} for="mfaSerial">
              <input
                id="mfaSerial"
                class="control code"
                spellcheck="false"
                placeholder="arn:aws:iam::111122223333:mfa/name"
                bind:value={mfaSerial}
              />
            </Row>
          {:else}
            <Row label={t("stage.accessKeyId")} for="accessKeyId">
              <input
                id="accessKeyId"
                class="control code"
                spellcheck="false"
                autocomplete="off"
                bind:value={accessKeyId}
              />
            </Row>
            <Row label={t("addStage.secret")} for="secret">
              <input id="secret" class="control code" type="password" autocomplete="off" bind:value={secret} />
            </Row>
          {/if}
          {#if needsCode}
            <Row label={t("signin.code")} for="code">
              <input
                id="code"
                class="control"
                inputmode="numeric"
                autocomplete="off"
                maxlength="6"
                placeholder={t("signin.code.hint")}
                bind:value={code}
              />
            </Row>
          {/if}
          <Row label={t("stage.region")} for="region">
            {@render regionSelect("region", region, (r) => (region = r))}
          </Row>
          {#if method === Method.MethodKey}
            <p class="warning"><strong>{t("addStage.keyWarning")}</strong><br />{t("addStage.keyWarning.text")}</p>
          {:else}
            <p>{t(profiles.length ? "addStage.profileNote" : "addStage.noProfiles")}</p>
          {/if}
        </Group>
      {/if}
      <Group title={t(method === Method.MethodSSO ? "addStage.step3" : "addStage.display")}>
        <Row label={t("stage.name")} for="name">
          <input id="name" class="control" maxlength="30" placeholder={t("addStage.name.hint")} bind:value={name} />
        </Row>
        <Row label={t("stage.color")}><ColorPicker value={color} onchange={(c) => (color = c)} /></Row>
      </Group>
    </div>
    <footer>
      <p class="error" role="alert">{error && t("signin.error", { error })}</p>
      <Button onclick={() => Windows.CloseAddStage()}>{t("button.cancel")}</Button>
      <Button type="submit" primary disabled={!complete || !!adding}>
        {t(adding ? "addStage.checking" : "addStage.title")}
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
  .sidebar {
    width: 236px;
    flex: none;
    box-sizing: border-box;
    padding: 10px;
    border-right: 1px solid var(--line);
    background: var(--bg);
  }
  .mac .sidebar {
    padding-top: 0;
    background: var(--sidebar);
  }
  /* The frosted glass of the window shows here. */
  .mac.native .sidebar {
    background: var(--glass);
  }
  .titlebar {
    height: 52px;
    flex: none;
    --wails-draggable: drag;
  }
  h2 {
    padding: 0 10px 4px;
    font-size: 11px;
    font-weight: 600;
    color: var(--muted);
  }
  /* The whole row shows the selection, so the radio button itself is hidden. */
  label:has(input[type="radio"]) {
    position: relative;
    padding: 7px 10px;
    display: flex;
    align-items: center;
    gap: 10px;
    border-radius: var(--radius);
  }
  label:has(input[type="radio"]:checked) {
    background: var(--selected);
    font-weight: 600;
  }
  label:has(input[type="radio"]:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  input[type="radio"] {
    position: absolute;
    opacity: 0;
  }
  label :global(svg) {
    color: var(--accent);
  }
  small {
    display: block;
    font-size: 11px;
    font-weight: 400;
    color: var(--muted);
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
