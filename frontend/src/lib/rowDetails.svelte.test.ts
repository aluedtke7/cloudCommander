import { expect, test, vi } from "vitest";
import { RowDetails } from "./rowDetails.svelte";

function create() {
  const finish: Record<string, (value: string) => void> = {};
  const request = vi.fn((row: string) => Object.assign(new Promise<string>((resolve) => (finish[row] = resolve)), { cancel: vi.fn() }));
  const details = new RowDetails<string, string>((row) => row, request as never, (error) => error);
  return { details, finish, asked: () => request.mock.calls.map(([row]) => row) };
}

test("reads required rows after those the user can see", async () => {
  const { details, finish, asked } = create();
  details.require([..."abcde"]);
  expect(asked()).toEqual(["a", "b", "c"]);
  details.show("e");
  finish.a("1");
  await vi.waitFor(() => expect(asked()).toEqual(["a", "b", "c", "e"]));
  details.hide("e"); // it is on its way
  finish.b("2");
  await vi.waitFor(() => expect(asked()).toEqual(["a", "b", "c", "e", "d"]));
});

test("keeps required rows while it reads them again", async () => {
  const { details, finish, asked } = create();
  details.require(["a"]);
  finish.a("old");
  await vi.waitFor(() => expect(details.of("a")).toBe("old"));
  details.refresh();
  expect([details.of("a"), asked()]).toEqual(["old", ["a", "a"]]);
  finish.a("new");
  await vi.waitFor(() => expect(details.of("a")).toBe("new"));
  expect(asked()).toHaveLength(2);
});

test("reads nothing more once it is stopped", async () => {
  const { details, finish, asked } = create();
  details.require([..."abcd"]);
  details.stop();
  finish.a("1");
  await Promise.resolve();
  expect([details.of("a"), asked()]).toEqual([undefined, ["a", "b", "c"]]);
});

test("reads visible rows again although the list draws them anew", async () => {
  const { details, finish, asked } = create();
  for (const row of "abcd") details.show(row);
  for (const row of "abc") finish[row]("old");
  await vi.waitFor(() => expect(asked()).toHaveLength(4));
  finish.d("old");
  await vi.waitFor(() => expect(details.of("d")).toBe("old"));
  details.refresh();
  for (const row of "abcd") details.hide(row);
  for (const row of "abcd") details.show(row);
  for (const row of "abc") finish[row]("new");
  await vi.waitFor(() => expect(asked().slice(4)).toEqual(["a", "b", "c", "d"]));
  expect(details.of("d")).toBe("old"); // until the new one is there
});
