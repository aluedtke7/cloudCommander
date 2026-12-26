import { Windows, type ViewState } from "../../bindings/github.com/aluedtke7/cloudCommander";

let reported = "";
let reporting = Promise.resolve();

/** Tells Go what a window shows, in the right order, so that its menu offers what applies. */
export function reportView(windowId: string, state: ViewState) {
  reporting = reporting.then(async () => {
    const next = JSON.stringify(state);
    if (next === reported) return;
    reported = next;
    await Windows.Shows(windowId, state).catch(() => {});
  });
}
