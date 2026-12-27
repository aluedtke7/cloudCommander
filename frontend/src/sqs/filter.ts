import { Service, type Filter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sqs";
import { stageFilters } from "../lib/stageFilter.svelte";

export const filterOf = stageFilters<Filter>(Service);
