# Pinned versions

Everything this repository downloads and then runs, installs or builds into a release is pinned by content.

## Pinned means bound to content

- A pin is a commit hash, or a hash in a committed file that is checked before the download is used.
- A version number, a tag or a branch is not a pin.
- The hash is committed in this repository. It is not fetched from the source at install time.
- Never reference `latest`, a version range or a wildcard.

## In this repository

- **Go modules:** `go.mod` and `go.sum`. Workflows set `GOFLAGS: -mod=readonly` and run `go mod verify`, so Go fails instead of changing either file. Do not run `go mod tidy` or `go get` in a workflow or a release hook.
- **Go toolchain:** the exact `toolchain` version in `go.mod`. Workflows set `GOTOOLCHAIN: local`, so Go never fetches another one.
- **Build tools** (Go, golangci-lint, GoReleaser, Terraform): `.github/scripts/install-tool.sh` downloads the release archive and checks it against `.github/tool-checksums.sha256` before unpacking. A tool or version that is not in that file cannot be installed. Do not use an action that fetches a tool by version (`setup-go`, `setup-terraform`, `golangci-lint-action`, `goreleaser-action`).
- **GitHub Actions:** full commit SHA with the version as a comment.
- **Runner image:** a version label (`ubuntu-24.04`), never `-latest`.
- Never pipe a download into a shell.

## Changing a version

- Take a release at the earliest 14 days after its publication. Dependabot uses the same `cooldown`.
- A build tool: replace its line in `.github/tool-checksums.sha256` with the archive name and the SHA-256 that the publisher lists for that release. For Go, change the `toolchain` line in `go.mod` in the same commit.
- A Terraform version for the acceptance tests: add its line to the checksum file and the version to the matrix in `test.yml`.
- A Go module: change `go.mod`, run `go mod tidy` locally, and commit `go.mod` and `go.sum` together. Record a new direct dependency in `OSS_DEPENDENCIES.md`.

## When the source offers no hash

Do not add the download. Look for a source that publishes a checksum or a commit, or raise it with the maintainers.

## Inventory and check

- `supply-chain/download-points.toml` lists every download point with its pin form. Add or change the entry in the same commit as the download.
- `checks/supply_chain_check.py` runs in the `Build` job. It fails on a download point that is not listed, and on a line that is not pinned the way its entry says. `checks/supply_chain_check_test.py` weakens a copy of this repository one pin at a time and expects the failure.
- Do not make the check pass by widening a `pattern`. Pin the download.
