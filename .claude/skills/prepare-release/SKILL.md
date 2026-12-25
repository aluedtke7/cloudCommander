---
name: prepare-release
description: Prepare a new cloudCommander release - pick the version, preview the grouped release notes and check that everything is ready to tag. Use when the user wants to release, publish a new version or see the release notes for the next version.
---

# Prepare a release

The user commits, tags and pushes. This skill only prepares and checks. Never commit, tag, push or publish.

1. **Check the state.** `git status` is clean, the branch is `main`, and tests and linters pass.
2. **Collect the changes** since the last tag:
   `git log "$(git describe --tags --abbrev=0)"..HEAD --format='%h %s'`. Without a tag, use the whole history.
3. **Propose the version** (semantic versioning): breaking change = major, `feat` = minor, otherwise patch.
   Before 1.0.0, breaking changes raise the minor version.
4. **Preview the release notes**, grouped by prefix as defined in docs/PLAN.md. Point out commits without a valid
   prefix and unclear wording, since users read these notes in the update dialog.
5. **Check the update path.** All targets are built, the update manifest is signed, and its version matches the tag.
6. **Hand over** the exact tag and push commands, each in its own code block, for the user to run.
