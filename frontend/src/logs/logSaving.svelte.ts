import { Dialogs, Events, type CancellablePromise } from "@wailsio/runtime";
import { Service, type Source } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/logs";
import { errorText } from "../lib/format";
import { t } from "../lib/preferences.svelte";

/** How long the result stays on the screen. */
const resultTime = 6_000;

/** Saves logs to files, one at a time. It goes on while the user looks at something else. */
export class LogSaving {
  /** The number of lines saved so far. */
  lines = $state(0);
  running = $state(false);
  /** The number of lines of a file that was just finished. */
  finished = $state<number>();
  #call: CancellablePromise<number> | undefined;
  #choosing = false;
  #timer = 0;

  constructor() {
    Events.On("logs:saving", ({ data }) => (this.lines = data));
  }

  /** Asks for a file and writes everything the sources have into it. */
  async save(stageId: string, sources: Source[], name: string) {
    if (this.running || this.#choosing || !sources.length) return;
    this.#choosing = true;
    const path = await Dialogs.SaveFile({ Filename: `${name}.log`, CanCreateDirectories: true }).catch(() => "");
    this.#choosing = false;
    if (!path) return;
    clearTimeout(this.#timer);
    this.lines = 0;
    this.finished = undefined;
    this.running = true;
    const call = Service.Save(stageId, sources, path);
    this.#call = call;
    try {
      this.finished = await call;
      this.#timer = window.setTimeout(() => (this.finished = undefined), resultTime);
    } catch (e) {
      // Otherwise the user has cancelled it. No log may be on the screen any more.
      if (this.#call === call) await Dialogs.Error({ Title: t("logs.saveFailed"), Message: errorText(e) }).catch(() => {});
    }
    this.#call = undefined;
    this.running = false;
  }

  cancel() {
    const call = this.#call;
    this.#call = undefined;
    call?.cancel();
  }
}

export const logSaving = new LogSaving();
