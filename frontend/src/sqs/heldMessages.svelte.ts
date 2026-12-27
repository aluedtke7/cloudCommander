import { Service, type Message } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
import { errorText } from "../lib/format";

/** A message with the time until which nobody else gets it. */
export type HeldMessage = Message & { until: number };

/** The messages of a queue that the user has received. The view creates it and lets go of them. */
export class HeldMessages {
  all = $state.raw<HeldMessage[]>([]);
  /** The IDs of those the user has ticked. */
  ticked = $state.raw<string[]>([]);
  loading = $state(false);
  error = $state("");
  /** Whether SQS had nothing more the last time. */
  exhausted = $state(false);
  now = $state(Date.now());
  #clock = 0;
  #closed = false;

  constructor(
    readonly stageId: string,
    readonly url: string,
  ) {}

  isReserved({ until }: HeldMessage): boolean {
    return until > this.now;
  }

  /** Those that are ticked and can be deleted for sure. */
  get deletable(): HeldMessage[] {
    return this.all.filter((m) => this.ticked.includes(m.id) && this.isReserved(m));
  }

  toggle(id: string) {
    this.ticked = this.ticked.includes(id) ? this.ticked.filter((other) => other !== id) : [...this.ticked, id];
  }

  /** Receives more messages. SQS counts that as an attempt to process them. */
  async receive(deadLetter: boolean) {
    if (this.loading) return;
    this.loading = true;
    this.error = "";
    try {
      const batch = await Service.Receive(this.stageId, this.url, deadLetter);
      const until = new Date(batch.until).getTime();
      // A standard queue may deliver a message twice at once. The last receipt counts.
      const received = [...new Map((batch.messages ?? []).map((m) => [m.id, { ...m, until }])).values()];
      this.exhausted = !received.length;
      // The same message comes again once it is no longer reserved.
      this.all = [...this.all.filter((m) => !received.some(({ id }) => id === m.id)), ...received];
      this.#tick();
      if (this.#closed) this.#letGo(received);
    } catch (e) {
      this.error = errorText(e);
    }
    this.loading = false;
  }

  /** Lets others receive messages again, by default all. It throws the reason if some could not be released. */
  async release(messages = this.all) {
    const reserved = messages.filter((m) => m.until > Date.now());
    if (!reserved.length) return;
    try {
      await Service.Release(this.stageId, this.url, reserved.map((m) => m.receipt));
    } finally {
      // Some may be released even if others are not.
      const ids = reserved.map((m) => m.id);
      this.all = this.all.map((m) => (ids.includes(m.id) ? { ...m, until: 0 } : m));
    }
  }

  /**
   * Deletes the given messages. Those that could not be deleted stay, and it throws the reason.
   * Once others may have received one again, SQS can accept the request without deleting it.
   */
  async delete(messages: HeldMessage[], typed: string, expired: string) {
    if (messages.some((m) => m.until <= Date.now())) throw new Error(expired);
    const { deleted, error } = await Service.Delete(this.stageId, this.url, typed, messages.map(({ id, receipt }) => ({ id, receipt })));
    this.#forget(deleted ?? []);
    if (error) throw new Error(error);
  }

  /** Forgets all messages, because the queue is empty now. */
  clear() {
    this.#forget(this.all.map((m) => m.id));
    this.exhausted = false;
  }

  /** Lets go of everything when the view closes. */
  close() {
    this.#closed = true;
    clearInterval(this.#clock);
    this.#letGo(this.all);
  }

  #forget(ids: string[]) {
    this.all = this.all.filter((m) => !ids.includes(m.id));
    this.ticked = this.ticked.filter((id) => !ids.includes(id));
  }

  /** Nobody is there to see an error. The messages come back by themselves a little later. */
  #letGo(messages: HeldMessage[]) {
    const receipts = messages.filter((m) => m.until > Date.now()).map((m) => m.receipt);
    if (receipts.length) Service.Release(this.stageId, this.url, receipts).catch(() => {});
  }

  /** Counts the seconds as long as something is reserved. */
  #tick() {
    clearInterval(this.#clock);
    this.now = Date.now();
    if (this.#closed) return;
    this.#clock = window.setInterval(() => {
      this.now = Date.now();
      if (!this.all.some((m) => this.isReserved(m))) clearInterval(this.#clock);
    }, 1000);
  }
}
