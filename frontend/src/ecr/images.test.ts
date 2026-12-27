import { expect, test, vi } from "vitest";
import type { Filter, Image, Placement, Repository, Scan, Trait, Use, Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr";
import { addressOf, comesFrom, hasTrait, lagOf, matches, routeOfUse, scanParts, severityLook, shortDigest, versionName, type RepositoryDetails } from "./images";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/ecr", () => ({
  Trait: { TraitVulnerable: "vulnerable", TraitBehind: "behind", TraitUnused: "unused" },
  UseKind: { UseService: "service", UseTask: "task", UseFunction: "function" },
  ScanState: { ScanNone: "none", ScanRunning: "running", ScanDone: "done", ScanOutdated: "outdated", ScanUnsupported: "unsupported", ScanFailed: "failed" },
}));

const scan = (change: object) => ({ state: "done", reason: "", critical: 0, high: 0, medium: 0, low: 0, other: 0, completed: null, ...change }) as Scan;
const repository = { name: "shop/Orders", uri: "111122223333.dkr.ecr.eu-central-1.amazonaws.com/shop/Orders" } as Repository;
const digest = `sha256:b0e6${"0".repeat(56)}41cc`;

test("finds repositories by name, tag and vulnerabilities", () => {
  const details = (change: object) => ({ newest: { tags: ["1.42.0"] }, scan: scan(change) }) as RepositoryDetails;
  const filter = (search: string, ...traits: string[]) => ({ search, traits }) as Filter;
  expect(matches(repository, filter(" orders "), undefined, undefined)).toBe(true);
  expect([matches(repository, filter("1.42"), undefined, undefined), matches(repository, filter("1.42"), details({}), undefined)]).toEqual([false, true]);
  const vulnerable = filter("", "vulnerable");
  expect([undefined, details({ medium: 3 }), details({ high: 1 }), details({ critical: 1 })].map((d) => matches(repository, vulnerable, d, undefined))).toEqual([false, false, true, true]);
});

test("says first what matters most", () => {
  const parts = (change: object) => scanParts(scan(change)).map(({ key, count }) => `${key} ${count}`);
  expect(parts({ critical: 1, high: 2, medium: 9 })).toEqual(["scan.critical 1", "scan.high 2"]);
  expect(parts({ medium: 3, low: 1 })).toEqual(["scan.medium 3"]);
  expect(parts({ low: 1, other: 2 })).toEqual(["scan.low 3"]);
  expect(parts({})).toEqual(["scan.clean 0"]);
  expect(parts({ state: "outdated", high: 2 })).toEqual(["scan.high 2"]);
  // Without a result, no image may look as if it were safe.
  for (const state of ["none", "running", "unsupported", "failed"]) expect(parts({ state })).toEqual([`scan.${state} 0`]);
});

test("names images", () => {
  expect(addressOf(repository, { digest, tags: ["1.42.0", "latest"] } as Image)).toBe(`${repository.uri}:1.42.0`);
  expect(addressOf(repository, { digest, tags: [] as string[] } as Image)).toBe(`${repository.uri}@${digest}`);
  expect([shortDigest(digest), shortDigest("sha256:abc")]).toEqual(["sha256:b0e6…41cc", "sha256:abc"]);
});

test("shows severities it does not know as AWS writes them", () => {
  expect([severityLook("HIGH").key, severityLook("UNTRIAGED").key]).toEqual(["severity.high", undefined]);
});

test("knows which repositories are behind or unused", () => {
  const stage = (stageId: string, error: string, ...behind: (number | null)[]) => ({ stageId, error, versions: behind.map((n) => ({ behind: n })) }) as Placement;
  const traits = (...placements: Placement[]) => ["behind", "unused"].filter((trait) => hasTrait(trait as Trait, undefined, { placements }));
  expect(traits(stage("dev", "", 0), stage("prod", "", 2))).toEqual(["behind"]);
  // An old version next to the newest one is no delay, for example a job that runs now and then.
  expect(traits(stage("dev", "", 0, 7), stage("prod", "", 0))).toEqual([]);
  expect([traits(stage("dev", "", null)), lagOf(stage("dev", "", null))]).toEqual([[], undefined]);
  expect(traits(stage("dev", ""), stage("prod", ""))).toEqual(["unused"]);
  // Nobody must take an image for unused only because something could not be read.
  expect(traits(stage("dev", ""), stage("prod", "denied"))).toEqual([]);
  expect(hasTrait("unused" as Trait, undefined, { placements: [], error: "denied" })).toBe(false);
  expect(hasTrait("unused" as Trait, undefined, undefined)).toBe(false);
});

test("leads to what runs an image", () => {
  const cluster = "arn:aws:ecs:eu-central-1:111122223333:cluster/main";
  const use = (kind: string) => ({ kind, name: "api", arn: "arn:f", cluster }) as Use;
  expect(routeOfUse("dev", use("service"))).toEqual({ stageId: "dev", view: "service", cluster, service: "arn:aws:ecs:eu-central-1:111122223333:service/main/api" });
  expect(routeOfUse("dev", use("task"))).toEqual({ stageId: "dev", view: "cluster", cluster });
  expect(routeOfUse("dev", use("function"))).toEqual({ stageId: "dev", view: "function", function: "arn:f" });
});

test("names a version by its tag or digest", () => {
  const version = (change: object) => ({ tag: "", digest: "", uses: [], ...change }) as unknown as Version;
  expect(versionName(version({ tag: "1.0", digest }))).toBe("1.0");
  expect(versionName(version({ uses: [{ digest }] }))).toBe("sha256:b0e6…41cc");
});

test("tells an image from its copy in another registry", () => {
  const from = (address: string) => comesFrom(repository, { address } as Use);
  expect([`${repository.uri}:1.0`, `${repository.uri}@${digest}`, repository.uri].map(from)).toEqual([true, true, true]);
  expect([`${repository.uri}/api:1.0`, `${repository.uri}-old:1.0`, "444455556666.dkr.ecr.eu-central-1.amazonaws.com/shop/Orders:1.0"].map(from)).toEqual([false, false, false]);
});
