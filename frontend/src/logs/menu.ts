import { Events } from "@wailsio/runtime";
import { Windows } from "../../bindings/github.com/aluedtke7/cloudCommander";

/** What the menus of the app offer for logs, as Go names it. */
export type LogCommand = "next" | "previous" | "json" | "copy" | "save";

/** The logs on the screen, with whether their marked entry has JSON. */
const shown = new Map<symbol, boolean>();
let reported = "";
let reporting = Promise.resolve();

/** Tells Go in the right order. One log often replaces another, which changes nothing. */
function report() {
  reporting = reporting.then(async () => {
    const state = { shown: shown.size > 0, json: [...shown.values()].some(Boolean) };
    if (JSON.stringify(state) === reported) return;
    reported = JSON.stringify(state);
    await Windows.ShowsLogs(state).catch(() => {});
  });
}

/** Connects a log with the menus of the app, until leave is called. */
export function useLogMenu(run: (command: LogCommand) => void) {
  const log = Symbol();
  const stopListening = Events.On("logs:command", ({ data }) => run(data as LogCommand));
  const setJson = (json: boolean) => {
    shown.set(log, json);
    report();
  };
  setJson(false);
  return {
    /** Says whether the marked entry has JSON. */
    setJson,
    leave() {
      stopListening();
      shown.delete(log);
      report();
    },
  };
}
