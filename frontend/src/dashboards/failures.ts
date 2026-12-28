import type { CancellablePromise } from "@wailsio/runtime";
import { Service, type Execution } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import type { ExecutionStatus } from "../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types";

/** A tile shows no more of a status. */
const enough = 100;

/**
 * Returns the latest executions with a status that started in a period. AWS begins
 * with the newest ones of all, so pages are empty until the list gets to the period.
 */
export function executionsIn(stageId: string, stateMachine: string, status: ExecutionStatus, since: string, until: string | null): CancellablePromise<Execution[]> {
  const readFrom = (next: string, found: Execution[]): CancellablePromise<Execution[]> =>
    Service.Executions(stageId, stateMachine, status, since, until, next).then((page) => {
      const all = [...found, ...(page.executions ?? [])];
      return page.next && all.length < enough ? readFrom(page.next, all) : all;
    });
  return readFrom("", []);
}
