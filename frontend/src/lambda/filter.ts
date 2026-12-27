import { Service, type Filter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { stageFilters, type StageFilter } from "../lib/stageFilter.svelte";

export type FunctionFilter = StageFilter<Filter>;

/** The list and the functions next to it share the filter, so that they show the same period. */
export const filterOf = stageFilters<Filter>(Service);
