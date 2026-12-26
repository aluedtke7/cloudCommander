import { Windows } from "../../bindings/github.com/aluedtke7/cloudCommander";

let waiting: (() => Promise<void>) | undefined;
let busy = false;

/** Lets Go keep the tabs of a window. It gets one state at a time, so that an older one never comes last. */
export async function saveTabs(windowId: string, tabs: string) {
  waiting = () => Windows.SaveTabs(windowId, tabs).catch(() => {}); // the next change tries again
  if (busy) return;
  busy = true;
  while (waiting) {
    const save: () => Promise<void> = waiting;
    waiting = undefined;
    await save();
  }
  busy = false;
}
