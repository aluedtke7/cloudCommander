import { beforeEach, expect, test, vi } from "vitest";
import type { Stage } from "../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { NewStage } from "./newStage.svelte";

const service = vi.hoisted(() => ({
  Profiles: vi.fn(),
  Accounts: vi.fn(),
  Roles: vi.fn(),
  SignInSession: vi.fn(),
  Add: vi.fn(),
}));
vi.mock("../bindings/github.com/aluedtke7/cloudCommander/internal/signin", () => ({ Service: service }));
vi.mock("../bindings/github.com/aluedtke7/cloudCommander/internal/stage", () => ({
  Color: { ColorTeal: "teal", ColorOrange: "orange", ColorBlue: "blue", ColorViolet: "violet", ColorGray: "gray" },
  Method: { $zero: "", MethodSSO: "sso", MethodProfile: "profile", MethodRole: "role", MethodKey: "key" },
  Protection: { ProtectionType: "type" },
}));

const answer = <T>(value: T) => Object.assign(Promise.resolve(value), { cancel: vi.fn() });
const failure = (text: string) => Object.assign(Promise.reject(new Error(text)), { cancel: vi.fn() });
const known = {
  color: "teal",
  region: "eu-west-1",
  login: { method: "sso", startUrl: "https://example.awsapps.com/start", ssoRegion: "eu-central-1" },
} as unknown as Stage;
const settled = () => new Promise((resolve) => setTimeout(resolve));

beforeEach(() => {
  vi.clearAllMocks();
  service.Profiles.mockReturnValue(
    answer([
      { name: "base", region: "us-east-1", mfa: false },
      { name: "deploy", region: "", mfa: true },
    ]),
  );
  service.Accounts.mockReturnValue(answer([{ id: "111122223333", name: "dev" }]));
  service.Roles.mockReturnValue(answer(["ReadOnly", "Admin"]));
  service.Add.mockReturnValue(answer({}));
});

test("starts with the Identity Center in use and a free color", async () => {
  const form = new NewStage([known]);
  await settled();
  expect([form.startUrl, form.region, form.color]).toEqual([known.login.startUrl, "eu-west-1", "orange"]);
  expect([form.account, form.role]).toEqual(["111122223333", ""]); // the user must choose the role
  form.name = "DEV";
  expect(form.complete).toBe(false);
  form.role = "ReadOnly";
  expect(form.complete).toBe(true);
  form.changeSession();
  expect([form.accounts, form.account, form.complete]).toEqual([null, "", false]);
});

test("takes the region of a profile and asks for its MFA code", async () => {
  const form = new NewStage([]);
  await settled();
  expect(form.region).toBe("eu-central-1");
  form.chooseMethod("profile" as never);
  form.name = "DEV";
  expect([form.region, form.needsCode, form.complete]).toEqual(["us-east-1", false, true]);
  form.chooseProfile("deploy");
  expect([form.needsCode, form.complete]).toEqual([true, false]);
  form.code = "123456";
  expect(await form.add()).toBe(true);
  expect(service.Add).toHaveBeenCalledWith(
    expect.objectContaining({ protection: "type", accountId: "", login: { method: "profile", profile: "deploy" } }),
    "",
    "123456",
  );
});

test("keeps the form after a failure, but not the code", async () => {
  service.Add.mockImplementation(() => failure("wrong code"));
  const form = new NewStage([]);
  await settled();
  form.chooseMethod("profile" as never);
  form.chooseProfile("deploy");
  form.name = "DEV";
  form.code = "000000";
  expect(await form.add()).toBe(false);
  expect([form.error, form.code, form.name, form.adding]).toEqual(["wrong code", "", "DEV", false]);
});

test("sends the secret only with an access key", async () => {
  const form = new NewStage([]);
  await settled();
  form.name = "KEY";
  form.secret = "hidden";
  form.accessKeyId = "AKIAIOSFODNN7EXAMPLE";
  form.chooseMethod("key" as never);
  await form.add();
  form.chooseMethod("profile" as never);
  await form.add();
  expect(service.Add.mock.calls.map((c) => c[1])).toEqual(["hidden", ""]);
});

test("a cancelled sign-in is no error", async () => {
  const form = new NewStage([]);
  let reject = (_: Error) => {};
  service.SignInSession.mockReturnValue(Object.assign(new Promise((_, r) => (reject = r)), { cancel: () => reject(new Error("cancelled")) }));
  const signIn = form.signIn();
  form.cancelBrowser();
  await signIn;
  expect([form.browser, form.error]).toEqual([undefined, ""]);
});
