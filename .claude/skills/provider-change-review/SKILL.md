---
name: provider-change-review
description: Review checklist for a change to this Terraform provider. Covers credentials in schema, state, logs and diagnostics, validation of resource arguments, HTTP client behaviour, what a release contains and how it is built and signed, and pinning of dependencies and build tools. Use before a pull request is opened or merged, and for any change under .github/, to go.mod, go.sum or .goreleaser.yml.
---

# Provider change review

Review the change on the current branch against the list below. Read the diff against `main` and follow changed code into what it affects: the resource or data source, its schema, the client call, the docs and the examples.

Give each item one result: **Pass**, **Not applicable** or **Action required**, with one sentence of evidence that names the file. Do not infer Pass from a description; read the code.

## 1. Credentials

- The API key is read from the provider configuration or `ALLQUIET_API_KEY` only. It is marked `Sensitive` in the schema.
- Every attribute that holds a secret (token, password, webhook secret, signing key, header value used for authentication) is `Sensitive: true`, in resources and data sources.
- No secret appears in a diagnostic, an error message, a `tflog` line or a test log. A request or response is not logged in full when it can carry one.
- Examples and tests use placeholder values, never a real key.

## 2. Input validation

- New arguments have validators for the values the API accepts (enumerations, lengths, formats, required combinations), so an invalid plan fails before a request is sent.
- A value from configuration that becomes part of a URL path or query is escaped.
- Changing an argument does what its plan modifier says (update in place or replace). An import produces the same state as a create.

## 3. HTTP client

- Requests go over HTTPS to the configured endpoint. Certificate verification is not disabled.
- Redirects, retries and timeouts keep their limits. A retry does not repeat a request that is not safe to repeat.
- Rate limiting is honoured, and a retry gives up with an error after its limit.
- The response body is closed, and an unexpected status becomes a diagnostic, not a panic.

## 4. Release

- `.goreleaser.yml` builds from the tagged commit only, with `go mod verify` as its hook and no step that changes `go.mod` or `go.sum`.
- The release contains the archives, the checksum file, its signature and the registry manifest, and nothing else.
- The release workflow runs on a version tag only. Its permissions and the secrets it uses are unchanged, or the change is explained in the pull request.
- No built executable or archive is committed.

## 5. Dependencies and build tools

Follow `.claude/rules/pinned-versions.md`.

- A new or changed Go module has its hash in `go.sum`, and a new direct dependency has an entry in `OSS_DEPENDENCIES.md`.
- A new or changed build tool has its archive and SHA-256 in `.github/tool-checksums.sha256`. Name the hash and where it was taken from.
- A new or changed action is pinned to a full commit SHA.
- `python3 checks/supply_chain_check.py` passes, and `supply-chain/download-points.toml` lists every download point the change adds.
- Workflows keep `permissions:` minimal, pass values from the event through `env:` into a `run:` step, and check out with `persist-credentials: false`.

## 6. Docs and compatibility

- `go generate ./...` leaves no difference.
- A change to a schema is backwards compatible for existing state, or the changelog says what users must do.
- `CHANGELOG.md` has an entry for a change users can see.

## Result

Write the result into the issue for the change: the items with their results, and for each **Action required** what has to change. A change is ready when no item is **Action required**.
