import type { CancellablePromise } from "@wailsio/runtime";
import { Service as SignIns, type Account, type Profile } from "../bindings/github.com/aluedtke7/cloudCommander/internal/signin";
import {
  Color,
  Method,
  Protection,
  type Login,
  type Stage,
} from "../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { errorText } from "./lib/format";

const defaultRegion = "eu-central-1";
const colors = [Color.ColorTeal, Color.ColorOrange, Color.ColorBlue, Color.ColorViolet, Color.ColorGray];

/** The form for a stage that does not exist yet. */
export class NewStage {
  method = $state<Method>(Method.MethodSSO);
  name = $state("");
  color = $state<Color>(Color.ColorTeal);
  region = $state(defaultRegion);

  startUrl = $state("");
  ssoRegion = $state(defaultRegion);
  /** Null without a sign-in. */
  accounts = $state.raw<Account[] | null>(null);
  account = $state("");
  roles = $state.raw<string[]>([]);
  role = $state("");

  profiles = $state.raw<Profile[]>([]);
  profile = $state("");
  roleArn = $state("");
  mfaSerial = $state("");
  code = $state("");

  accessKeyId = $state("");
  secret = $state("");

  /** The sign-in the user has to finish in the browser. */
  browser = $state.raw<CancellablePromise<void>>();
  error = $state("");
  #adding = $state.raw<CancellablePromise<unknown>>();

  constructor(existing: Stage[]) {
    this.color = colors.find((c) => !existing.some((s) => s.color === c)) ?? Color.ColorTeal;
    // Most users have one Identity Center, so start with the one in use.
    const known = existing.find((s) => s.login.method === Method.MethodSSO);
    if (known) {
      this.startUrl = known.login.startUrl ?? "";
      this.ssoRegion = known.login.ssoRegion ?? defaultRegion;
      this.region = known.region;
      this.#loadAccounts();
    }
    this.#loadProfiles();
  }

  get adding(): boolean {
    return !!this.#adding;
  }

  get #usesProfile(): boolean {
    return this.method === Method.MethodProfile || this.method === Method.MethodRole;
  }

  get needsCode(): boolean {
    if (this.method === Method.MethodRole && this.mfaSerial.trim()) return true;
    return this.#usesProfile && !!this.#chosenProfile?.mfa;
  }

  get #chosenProfile(): Profile | undefined {
    return this.profiles.find((p) => p.name === this.profile);
  }

  get complete(): boolean {
    if (!this.name.trim() || (this.needsCode && !/^\d{6}$/.test(this.code))) return false;
    switch (this.method) {
      case Method.MethodSSO:
        return !!this.accounts && !!this.account && !!this.role;
      case Method.MethodProfile:
        return !!this.profile;
      case Method.MethodRole:
        return !!this.profile && !!this.roleArn.trim();
      case Method.MethodKey:
        return !!this.accessKeyId.trim() && !!this.secret.trim();
      default:
        return false;
    }
  }

  chooseMethod(method: Method) {
    this.method = method;
    this.error = "";
    this.chooseProfile(this.profile);
  }

  /** Selects a profile and its region. */
  chooseProfile(name: string) {
    this.profile = name;
    const region = this.#chosenProfile?.region;
    if (region && this.#usesProfile) this.region = region;
  }

  async #loadProfiles() {
    try {
      this.profiles = (await SignIns.Profiles()) ?? [];
      this.chooseProfile(this.profiles[0]?.name ?? "");
    } catch (e) {
      this.error = errorText(e);
    }
  }

  /** Forgets what belonged to another Identity Center. */
  changeSession() {
    this.cancelBrowser();
    this.accounts = null;
    this.account = this.role = "";
  }

  async #loadAccounts() {
    const { startUrl, ssoRegion } = this;
    try {
      const found = await SignIns.Accounts(startUrl, ssoRegion);
      if (startUrl !== this.startUrl || ssoRegion !== this.ssoRegion) return;
      this.accounts = found;
      if (found?.length === 1) await this.selectAccount(found[0].id);
    } catch (e) {
      this.error = errorText(e);
    }
  }

  async selectAccount(id: string) {
    this.account = id;
    this.role = "";
    this.roles = [];
    try {
      const found = (await SignIns.Roles(this.startUrl, this.ssoRegion, id)) ?? [];
      if (this.account !== id) return;
      this.roles = found;
      // The user picks the role, the first one may allow far too much.
      if (found.length === 1) this.role = found[0];
    } catch (e) {
      this.error = errorText(e);
    }
  }

  async signIn() {
    this.error = "";
    const call = SignIns.SignInSession(this.startUrl, this.ssoRegion);
    this.browser = call;
    try {
      await call;
      await this.#loadAccounts();
    } catch (e) {
      if (this.browser === call) this.error = errorText(e);
    } finally {
      if (this.browser === call) this.browser = undefined;
    }
  }

  cancelBrowser() {
    const call = this.browser;
    this.browser = undefined;
    call?.cancel();
  }

  /** Adds the stage and reports whether that has worked. */
  async add(): Promise<boolean> {
    this.error = "";
    const secret = this.method === Method.MethodKey ? this.secret : "";
    this.#adding = SignIns.Add(this.#stage(), secret, this.needsCode ? this.code : "");
    try {
      await this.#adding;
      return true;
    } catch (e) {
      this.error = errorText(e);
      this.code = ""; // a code works only once
      return false;
    } finally {
      this.#adding = undefined;
    }
  }

  cancel() {
    this.browser?.cancel();
    this.#adding?.cancel();
  }

  #stage(): Stage {
    return {
      id: "",
      name: this.name,
      color: this.color,
      region: this.region,
      accountId: this.method === Method.MethodSSO ? this.account : "",
      protection: Protection.ProtectionType,
      login: this.#login(),
    };
  }

  #login(): Login {
    const { method, profile } = this;
    switch (method) {
      case Method.MethodSSO:
        return { method, startUrl: this.startUrl, ssoRegion: this.ssoRegion, roleName: this.role };
      case Method.MethodRole:
        return { method, profile, roleArn: this.roleArn, mfaSerial: this.mfaSerial };
      case Method.MethodKey:
        return { method, accessKeyId: this.accessKeyId };
      default:
        return { method, profile };
    }
  }
}
