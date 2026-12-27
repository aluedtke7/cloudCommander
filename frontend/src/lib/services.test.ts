import { expect, test, vi } from "vitest";
import { awsServices } from "./routes";
import { services } from "./services";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({ Kind: {} }));

test("lists all services in alphabetical order", () => {
  const labels = services.map((s) => s.label);
  expect(labels).toEqual([...labels].sort((a, b) => a.localeCompare(b)));
  expect(new Set(services.map((s) => s.service))).toEqual(new Set(awsServices));
});
