import { Service, type Details, type Query } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dynamodb";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { errorText } from "../lib/format";
import { draftOf, finished, type Attributes } from "./items";

/** What the user is looking for in a table, and what was found. */
export class ItemSearch {
  /** The form. Nothing is sent before the user asks for it, because AWS charges for what it reads. */
  draft = $state<Query>();
  recent = $state.raw<Query[]>([]);
  /** The query that the items belong to. The form may be about another one by now. */
  asked = $state.raw<Query>();
  items = $state.raw<Attributes[]>([]);
  /** How many items AWS has looked at, and what it charges for that. */
  read = $state(0);
  units = $state(0);
  /** Empty if there is nothing more. */
  next = $state("");
  loading = $state(false);
  error = $state("");
  /** Says why a query was not remembered. */
  savingError = $state("");
  /** The places of items that were read from the table, as the index does not have all of their attributes. */
  completed = $state.raw<number[]>([]);
  /** The place of the chosen item in the list. */
  chosen = $state<number>();

  constructor(
    readonly stageId: string,
    readonly table: string,
  ) {}

  /** Fills the form with the last query, or with an empty one. */
  async begin(details: Details) {
    if (this.draft) {
      // The user has come back, and the indexes may have changed meanwhile.
      this.draft = draftOf(details, this.draft.index, this.draft);
    } else {
      this.recent = (await Service.RecentQueries(this.stageId, this.table).catch(() => null)) ?? [];
      const last = this.recent[0];
      this.draft ??= draftOf(details, last?.index ?? "", last);
    }
  }

  /** Begins anew with what is in the form. */
  async run(partitions: number) {
    if (this.loading) return;
    this.asked = finished($state.snapshot(this.draft!) as Query, partitions);
    this.items = [];
    this.completed = [];
    this.read = this.units = 0;
    this.next = "";
    this.chosen = undefined;
    this.#remember(this.asked);
    await this.more();
  }

  async more() {
    if (this.loading || !this.asked) return;
    this.loading = true;
    this.error = "";
    try {
      const page = await Service.Items(this.stageId, this.asked, this.next);
      this.items = [...this.items, ...(page.items ?? []).map((text) => JSON.parse(text) as Attributes)];
      this.read += page.read;
      this.units += page.units;
      this.next = page.next;
    } catch (e) {
      this.error = errorText(e);
    }
    this.loading = false;
  }

  /** Puts the whole item in the place of one that an index has returned. */
  complete(index: number, text: string) {
    this.items = this.items.with(index, JSON.parse(text) as Attributes);
    this.completed = [...this.completed, index];
  }

  /** Takes a deleted item off the list. */
  remove(index: number) {
    this.items = this.items.toSpliced(index, 1);
    this.completed = this.completed.filter((i) => i !== index).map((i) => (i > index ? i - 1 : i));
    this.chosen = undefined;
  }

  async #remember(query: Query) {
    this.savingError = "";
    try {
      this.recent = (await Service.RememberQuery(this.stageId, query)) ?? [];
    } catch (e) {
      this.savingError = errorText(e);
    }
  }
}

const searches = new WeakMap<object, Map<string, ItemSearch>>();

/** Returns what a pane has looked for in a table. It is still there when the user comes back, as reading it again costs money. */
export function searchOf(pane: object, { id, accountId, region }: Stage, table: string): ItemSearch {
  const all = searches.get(pane) ?? new Map<string, ItemSearch>();
  searches.set(pane, all);
  // The stage may belong to another account by now.
  const key = [id, accountId, region, table].join("|");
  const search = all.get(key) ?? new ItemSearch(id, table);
  all.set(key, search);
  return search;
}
