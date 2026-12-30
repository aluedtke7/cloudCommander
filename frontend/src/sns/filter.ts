import { Service, type Filter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/sns";
import { stageFilters } from "../lib/stageFilter.svelte";

export const filterOf = stageFilters<Filter>(Service);
