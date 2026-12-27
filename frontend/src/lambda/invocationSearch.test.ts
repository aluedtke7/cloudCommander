import { beforeEach, expect, test, vi } from "vitest";
import type { Call } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { InvocationSearch } from "./invocationSearch";

const aws = vi.hoisted(() => ({ FindInvocation: vi.fn() }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda", () => ({ Service: aws }));

const call = { function: "orders", requestId: "id-1" } as Call;
const later: (() => void)[] = [];
const cancelNext = vi.fn();
const pane = { after: (_: number, run: () => void) => (later.push(run), cancelNext) };
const answers = (value: unknown) => aws.FindInvocation.mockImplementation(() => Object.assign(Promise.resolve(value), { cancel: vi.fn() }));

beforeEach(() => {
  vi.resetAllMocks();
  later.length = 0;
});

test("looks again until the log has arrived", async () => {
  answers({ invocation: null });
  const search = new InvocationSearch("dev", pane);
  await search.find(call, () => true);
  expect(later).toHaveLength(1);
  answers({ invocation: { requestId: "id-1" } });
  later[0]();
  await vi.waitFor(() => expect(search.found.value?.invocation?.requestId).toBe("id-1"));
  expect(later).toHaveLength(1);
});

test("gives up when the log cannot appear any more, or nobody looks", async () => {
  answers({ invocation: null });
  const search = new InvocationSearch("dev", pane);
  await search.find(call, () => false);
  expect(later).toHaveLength(0);
  await search.find(call, () => true);
  search.stop();
  expect(cancelNext).toHaveBeenCalled();
});
