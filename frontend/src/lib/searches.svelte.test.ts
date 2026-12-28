import { expect, test } from "vitest";
import { searchOf } from "./searches.svelte";

test("keeps the search of a list for each stage", () => {
  searchOf("dev", "clusters").text = " Ord";
  const again = searchOf("dev", "clusters");
  expect([again.matches("orders"), again.matches("billing")]).toEqual([true, false]);
  expect([searchOf("prod", "clusters").text, searchOf("dev", "logGroups").text]).toEqual(["", ""]);
});
