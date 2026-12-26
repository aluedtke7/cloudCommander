import { expect, test, vi } from "vitest";
import { useLogMenu } from "./menu";

const mock = vi.hoisted(() => ({ ShowsLogs: vi.fn(() => Promise.resolve()), On: vi.fn(() => () => {}) }));
vi.mock("@wailsio/runtime", () => ({ Events: { On: mock.On } }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander", () => ({ Windows: mock }));

test("reports only changes of what is shown", async () => {
  const states = async () => {
    await new Promise((resolve) => setTimeout(resolve));
    return (mock.ShowsLogs.mock.calls as unknown as [{ shown: boolean; json: boolean }][]).map(([s]) => [s.shown, s.json]);
  };
  const first = useLogMenu(() => {});
  expect(await states()).toEqual([[true, false]]);
  const second = useLogMenu(() => {});
  first.leave();
  expect(await states()).toHaveLength(1);
  second.setJson(true);
  second.setJson(true);
  expect((await states()).slice(1)).toEqual([[true, true]]);
  second.leave();
  expect((await states()).slice(2)).toEqual([[false, false]]);
  useLogMenu(() => {}).leave(); // gone before anything was reported
  expect(await states()).toHaveLength(3);
});
