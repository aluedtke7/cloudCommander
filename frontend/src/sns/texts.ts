import { Answer, Reason, type Recipient } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sns";
import { t } from "../lib/preferences.svelte";

const protocols: Record<string, string> = { sqs: "SQS", lambda: "Lambda", http: "HTTP", https: "HTTPS", sms: "SMS", firehose: "Firehose" };

export function protocolText(protocol: string): string {
  if (protocol.startsWith("email")) return t("topic.protocol.email");
  if (protocol === "application") return t("topic.protocol.application");
  return protocols[protocol] ?? protocol;
}

/** Says why a target does not get a message, or why that is not certain. */
export function reasonText({ answer, reason, key }: Recipient): string {
  switch (reason) {
    case Reason.ReasonPending:
      return t("publish.reason.pending");
    case Reason.ReasonMissing:
      return t("publish.reason.missing", { key });
    case Reason.ReasonDifferent:
      return t("publish.reason.different", { key });
    case Reason.ReasonNoJSON:
      return t(answer === Answer.No ? "publish.reason.noJSON" : "publish.reason.noObject");
    case Reason.ReasonUnknown:
      return key ? t("publish.reason.unclear", { key }) : t("publish.reason.unknown");
    default:
      return "";
  }
}
