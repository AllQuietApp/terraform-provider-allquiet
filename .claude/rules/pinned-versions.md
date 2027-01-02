# Pinned versions

Everything this repository downloads and then runs, installs or builds into a release has a fixed reference.

## What fixed means

- Go modules and GitHub Actions are bound to content: a hash in `go.sum`, a full commit SHA.
- Build tools that an action installs carry one exact version.
- Never reference `latest`, a version range, a wildcard, a tag or a branch.

## In this repository

- **Go modules:** `go.mod` and `go.sum`. The build job and the release hook run `go mod verify`. Do not run `go mod tidy`, `go get` or `go install` in a workflow or a release hook.
- **Go toolchain:** the exact `toolchain` version in `go.mod`, which `setup-go` reads through `go-version-file`.
- **Build tools** (golangci-lint, GoReleaser, Terraform): one exact version in the `with:` block of the action that installs them, or in the test matrix.
- **GitHub Actions:** full commit SHA with the version as a comment.
- **Runner image:** a version label (`ubuntu-24.04`), never `-latest`.
- A download in a script needs a committed SHA-256 that is checked before the file is used. Never pipe a download into a shell.

## Changing a version

- Take a release at the earliest 14 days after its publication. Dependabot opens no pull requests for new versions (`open-pull-requests-limit: 0`); updates are made by hand.
- A build tool: change its exact version in the workflow.
- An action: take the commit of the release tag, and keep the version comment.
- A Go module: change `go.mod`, run `go mod tidy` locally, and commit `go.mod` and `go.sum` together. Record a new direct dependency in `OSS_DEPENDENCIES.md`.

## Inventory and check

- `supply-chain/download-points.toml` lists every download point with its pin form. Add or change the entry in the same commit as the download.
- `checks/supply_chain_check.py` runs in the `Build` job. It fails on a download point that is not listed, and on a line that does not show the reference its entry says. `checks/supply_chain_check_test.py` weakens a copy of this repository one pin at a time and expects the failure.
- Do not make the check pass by widening a `pattern`. Pin the download.
