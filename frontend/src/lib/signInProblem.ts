import { t } from "./preferences.svelte";

/** How Go words that AWS did not accept an MFA code, see errCodeRejected. */
const codeRejected = "AWS rejected the MFA code";

/** Explains why a sign-in failed. */
export function signInProblem(error: string): string {
  return error.includes(codeRejected) ? t("signin.codeRejected") : t("signin.error", { error });
}
