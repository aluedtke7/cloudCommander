import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import type { Description } from "./tabs";
import type { Tab } from "./workspace.svelte";
import { words } from "./search";

/** A tab in a list of all. The note says what it shows. */
export type TabEntry = Pick<Description, "title" | "icon" | "stages"> & { tab: Tab; note: string };

/** The tabs of one stage, or those of several or none, which have no stage here. */
export type TabGroup = { key: string; stage?: Stage; entries: TabEntry[] };

/** Finds the tabs with all words in their title, their note or the names of their stages. */
export function findTabs(all: TabEntry[], query: string): TabEntry[] {
  const wanted = words(query);
  return all.filter(({ title, note, stages }) => {
    const text = [title, note, ...stages.map((s) => s.name)].join("\n").toLowerCase();
    return wanted.every((word) => text.includes(word));
  });
}

/** Puts tabs of the same stage together. The stages have the given order, the tabs keep theirs. */
export function groupTabs(all: TabEntry[], stages: Stage[]): TabGroup[] {
  const ofStage = stages.map((stage) => ({ key: stage.id, stage, entries: all.filter((e) => e.stages.length === 1 && e.stages[0].id === stage.id) }));
  const several = { key: "several", entries: all.filter((e) => e.stages.length > 1) };
  const none = { key: "none", entries: all.filter((e) => !e.stages.length) };
  return [...ofStage, several, none].filter((group) => group.entries.length);
}
