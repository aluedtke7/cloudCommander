import { expect, test, vi } from "vitest";
import { refuseDroppedLinks } from "./foreignLinks";

test("does not open what is dropped, but lets inputs have text", () => {
  class Input {}
  vi.stubGlobal("HTMLInputElement", Input);
  vi.stubGlobal("HTMLTextAreaElement", class {});
  const listeners = new Map<string, (event: unknown) => void>();
  refuseDroppedLinks({ addEventListener: (type: string, listener: unknown) => listeners.set(type, listener as (event: unknown) => void) });
  const prevented = (type: string, target: unknown) => {
    const preventDefault = vi.fn();
    listeners.get(type)!({ target, preventDefault });
    return preventDefault.mock.calls.length > 0;
  };
  expect([...listeners.keys()]).toEqual(["dragover", "drop"]);
  expect([prevented("dragover", {}), prevented("drop", {}), prevented("drop", null)]).toEqual([true, true, true]);
  expect([prevented("dragover", new Input()), prevented("drop", new Input())]).toEqual([false, false]);
  vi.unstubAllGlobals();
});
