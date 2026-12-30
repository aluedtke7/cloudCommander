import { isJson } from "../stepfunctions/json";

/** How a receiver or a filter reads an attribute. */
export const attributeTypes = ["String", "Number", "String.Array"] as const;
export type DraftAttribute = { name: string; type: (typeof attributeTypes)[number]; value: string };

/** The most that SQS allows, also for messages that come from SNS. */
export const mostAttributes = 10;

/** Unlike crypto.randomUUID, this also works on pages with a scheme of their own, as on macOS. */
const newId = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");

/** A message that the user writes for a queue or a topic. */
export class MessageDraft {
  body = $state("");
  group = $state("");
  deduplication = $state("");
  attributes = $state<DraftAttribute[]>([]);

  constructor(
    readonly fifo: boolean,
    /** Whether AWS takes the deduplication ID from the content. */
    readonly contentDeduplication: boolean,
  ) {
    // Without an ID, AWS would refuse the message.
    if (fifo && !contentDeduplication) this.deduplication = newId();
  }

  /** The attributes without those that the user has left empty. */
  get filled(): DraftAttribute[] {
    return this.attributes.filter((a) => a.name || a.value);
  }

  get valid(): boolean {
    const { filled } = this;
    return (
      !!this.body &&
      (!this.fifo || (!!this.group && (this.contentDeduplication || !!this.deduplication))) &&
      filled.every((a) => a.name && a.value && fitsType(a)) &&
      new Set(filled.map((a) => a.name)).size === filled.length
    );
  }
}

/** Whether AWS would accept the value of an attribute. */
export function fitsType({ type, value }: DraftAttribute): boolean {
  if (type === "Number") return isJson(value) && typeof JSON.parse(value) === "number";
  if (type === "String.Array") return isJson(value) && Array.isArray(JSON.parse(value));
  return true;
}
