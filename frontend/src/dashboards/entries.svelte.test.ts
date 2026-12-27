import { expect, test, vi } from "vitest";
import { logMenu } from "../logs/menu.svelte";
import { Entries, messageOf, withIds, type Entry } from "./entries.svelte";

const pane = { visible: true, active: true };
vi.mock("../lib/workspace.svelte", () => ({ usePane: () => pane }));
vi.mock("@wailsio/runtime", () => ({ Clipboard: { SetText: vi.fn() } }));

const entry = (id: string, message: string): Entry => ({ id, time: "", message });

test("opens the marked entry as JSON and steps through the others", () => {
  let all = [entry("a", "plain"), entry("b", '{"level":"error"}'), entry("c", "last")];
  const entries = new Entries(() => all);
  entries.mark(all[0]);
  logMenu.for("json")!.run("json");
  expect(entries.opened).toBeUndefined(); // has no JSON
  entries.mark(all[1]);
  logMenu.for("json")!.run("json");
  expect(entries.opened?.id).toBe("b");
  entries.step(1);
  entries.step(1); // stays at the end
  expect([entries.opened?.id, entries.marked?.id]).toEqual(["c", "c"]);
  all = [entry("d", "new")];
  entries.step(-1); // the entry is gone, and all before it
  expect(entries.opened?.id).toBe("c");
  entries.step(1);
  expect(entries.opened?.id).toBe("d");
  entries.leave();
  expect(logMenu.for("json")).toBeUndefined();
});

test("keeps the IDs of entries that are the same", () => {
  const ids = withIds([{ key: "x" }, { key: "y" }, { key: "x" }]).map((e) => e.id);
  expect(ids).toEqual(["1|x", "1|y", "2|x"]);
});

test("finds the log entry in a row", () => {
  const json = '{"level":"error"}';
  expect(messageOf(["@timestamp", "@message"], ["now", json])).toBe(json);
  expect(messageOf(["@message", "details"], ["failed", json])).toBe(json);
  expect(messageOf(["@timestamp", "@message"], ["now", "failed"])).toBe("failed");
  expect(messageOf(["type", "count(*)"], ["Timeout", "10"])).toBe("Timeout\t10");
});
