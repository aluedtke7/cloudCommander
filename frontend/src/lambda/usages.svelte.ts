import { Service, type Function, type Usage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { RowDetails } from "../lib/rowDetails.svelte";

/** What triggers functions and how much memory they need. */
export class Usages extends RowDetails<Function, Usage> {
  constructor(stageId: string) {
    super(
      (f) => f.arn,
      (f) => Service.Usage(stageId, f),
      (error) => ({ triggers: [], memory: 0, triggersError: error, memoryError: error }),
    );
  }
}
