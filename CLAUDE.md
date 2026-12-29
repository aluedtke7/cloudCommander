# cloudCommander

Desktop app for macOS, Linux and Windows that gives access to AWS resources, similar to the AWS console but
better at the things listed under "Product goals". First services: Step Functions and ECS, plus the CloudWatch
Logs that belong to them.

The parent folder's CLAUDE.md describes a different project (dew-point-fan, TinyGo, ESP32). Its project
description does not apply here. Its working rules (think first, simplicity, surgical changes, verifiable goals)
and "write unit tests, mock external parts" do apply.

The roadmap, architecture and open questions are in [docs/PLAN.md](docs/PLAN.md). Read it before starting a milestone.

## Working rules

- **The user makes all git commits.** Never run `git commit`, `git push`, `git tag` or create a release. When work is
  ready, propose an English commit message with a Conventional Commits prefix. Users read it in the release notes.
- **Run a code review after every code change** (`/code-review`), once tests pass and before reporting the work as
  done. Fix confirmed findings, then re-run the tests. Changes to documentation only do not need one.
- **Ask when unsure.** Do not settle open product or design decisions yourself; the open ones are in docs/PLAN.md.
- Record decisions the user makes in docs/PLAN.md.
- **Keep README.md up to date.** It describes the features, each area with a screenshot from `screenshots/`. When a
  change adds or alters a feature, update its text, and take the screenshots again that no longer match:
  `node frontend/screenshots/shoot.mjs [name …]` after a build. They only show made-up data and are 1024 pixels wide
  or high at most.

## Stack

- Go, Wails **v3.2.0** (pin the CLI, the Go module and `@wailsio/runtime` to the same version)
- Go module path: `github.com/aluedtke7/cloudCommander`, MIT license
- Svelte 5 with TypeScript and Vite
- AWS SDK for Go v2. No calls to the `aws` CLI and no scraping of the console.

Wails v3 differs a lot from v2 and most examples online are for v2. Check the v3.2.0 module source
(`go list -m -f '{{.Dir}}' github.com/wailsapp/wails/v3`) before using an API from memory.

Commands: `wails3 build` creates `frontend/bindings` and `frontend/dist`, which are not in Git but needed to compile and
test. Then `wails3 task test` runs all checks. Translations are in `frontend/src/locales`, used by Go (menus) and Svelte.

## Product goals

1. DEV and PROD (several accounts and regions) are usable at the same time, side by side. The stage is always visible.
2. Filters and sorting are remembered per resource and stage, and survive a restart.
3. It is obvious whether a Step Functions execution started ECS tasks, and which ones.
4. The CloudWatch Logs of those tasks are one click away from the execution.
5. Windows, tabs and views can be restored on start (setting).

## Conventions

- Follow the Clean Code guidelines: names that say what something is for, small functions with one job and one level of
  abstraction, no duplicated logic, no hidden side effects, errors handled where they occur. Comments explain why, not
  what. Leave code you touch cleaner than you found it, within the scope of the task.
- Idiomatic Go, formatted with `gofmt`, checked with `golangci-lint`. Code, comments and identifiers are in English.
- AWS access only in Go, behind small interfaces declared by the consumer, so tests use fakes. Tests never call AWS.
- Every AWS call takes a `context.Context` and names its stage explicitly. There is no global "current account".
- UI text goes through the translation files, always in German and English. AWS terms (Execution, Task, Cluster)
  stay in English in both.
- One set of Svelte components for both styles. The macOS (frosted glass) and Classic (Windows, Linux) styles differ in
  the window shell and in design tokens, not in duplicated views.
- The macOS style always follows Apple's Human Interface Guidelines. Check them before designing or changing anything in it.
- Never convey status or stage by color alone; add text or an icon.

## Safety

- Every action that changes something in AWS needs a confirmation that names the stage, account and resource.
- Each stage has a protection level: read-only, confirm, or confirm by typing the resource name. New stages default to
  typing the name. Enforce the level in Go, not only in the UI.
- Access keys and tokens live only in the system keychain. Never write them to settings, logs or error messages.
- `internal/signin` hands out credentials per stage and refuses them if they belong to another account than the stage.
- The repository is public: no real account IDs, ARNs, resource names or log excerpts in code, tests or docs. Use
  the AWS documentation accounts `111122223333` and `444455556666`.

## Updates

- Do not use `updater.Config.CheckInterval`: in v3.2.0 it calls `CheckAndInstall`, which downloads without asking.
  The app runs its own 6-hour timer that calls `Check` and shows the release notes first.
- The Wails GitHub provider only verifies checksums. Signature checks need the endpoint provider with a signed manifest.
- `build/version.txt` and the other version fields stay at 0.0.0. The release workflow sets them from the tag.
- Release notes are grouped by commit prefix, so prefixes must be right.
