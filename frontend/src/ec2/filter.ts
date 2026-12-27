import { Service, type Filter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ec2";
import { stageFilters } from "../lib/stageFilter.svelte";

export const filterOf = stageFilters<Filter>(Service);
