import { expect, test } from "vitest";
import type { Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
import { ChosenTask } from "./chosenTask.svelte";

test("keeps the task after ECS has forgotten it", () => {
  const task = (arn: string, state: string) => ({ arn, state }) as unknown as Task;
  const chosen = new ChosenTask();
  expect(chosen.in([task("a", "running")])).toBeUndefined();
  chosen.arn = "a";
  expect(chosen.in([task("a", "running")])?.state).toBe("running");
  expect(chosen.in([task("a", "failed")])?.state).toBe("failed");
  expect(chosen.in([task("b", "running")])?.state).toBe("failed");
  chosen.arn = "b";
  expect(chosen.in([])).toBeUndefined();
});
