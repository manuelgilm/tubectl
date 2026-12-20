# Contributing to tubectl

Thanks for your interest in improving tubectl. This project is **open core**:
the CLI, core packages, and single-tenant worker are licensed under
Apache-2.0. The hosted multi-tenant service is developed separately and is not
part of this repository.

## Code of Conduct

By participating, you agree to follow the
[Code of Conduct](CODE_OF_CONDUCT.md).

## Contributor License Agreement

Before a pull request can be merged, you must sign the
[Individual Contributor License Agreement](CLA.md). The CLA allows the
maintainer to keep the project sustainable, including offering the hosted
service and relicensing the project if needed.

Sign it by commenting on your pull request with:

> I have read the CLA Document and I hereby sign the CLA.

## Development

Requirements:

- Go, using the version declared in `go.mod`
- GNU Make (optional, for the Makefile targets)

Common commands:

```bash
go test ./...          # run the test suite
go vet ./...           # static checks
go build ./...         # compile
gofmt -w <files>       # format changed Go files
make build             # tests, then build ./bin/tubectl
```

For workflow changes, run [`actionlint`](https://github.com/rhysd/actionlint)
on the files you touched.

## CI

Pull requests run the `Worker image` pipeline, which calls:

- `CI`: formatting, `go mod tidy`, `go vet`, tests against Postgres, build,
  and coverage gates (40% total, 60% for `internal/storage/postgres`).
- `Security`: gitleaks, CodeQL, and dependency review.

The image build runs only on `main`, after both checks succeed.

Run `golangci-lint` and `actionlint` locally before opening a pull request.

## Pull request process

1. Fork the repository or create a topic branch.
2. Keep the change focused; separate unrelated refactors.
3. Add or update tests for behavior changes.
4. Update the documentation (`README.md`, `commands.md`, `infra/README.md`)
   when behavior or configuration changes.
5. Open a pull request and complete the checklist.
6. Sign the CLA if this is your first contribution.

Please do not include secrets, OAuth tokens, customer data, or production
Terraform state in a pull request.

## Open-core boundary

This repository contains the self-hostable core: the CLI, YouTube/AI clients,
storage packages, and the single-tenant worker. The following belong in the
private cloud repository and should not be added here:

- multi-tenant control plane and tenant onboarding
- hosted billing, subscriptions, and usage metering
- managed knowledge bases and the web approval inbox
- analytics, conversion tracking, and store integrations
- production infrastructure and customer data

If you are unsure where a change belongs, open an issue first.

## Commit style

Use clear, imperative commit messages, optionally with a conventional prefix:

```text
feat(worker): ...
fix(cli): ...
docs: ...
chore(ci): ...
```

## Releasing

Releases are driven by the `version` file.

1. Update `version` to the next semver value (no leading `v`).
2. Add a `## [<version>]` entry to `CHANGELOG.md`; the release workflow uses
   that section as the GitHub Release notes.
3. Commit and merge the change to `main`.
4. `.github/workflows/release.yaml` creates the `v<version>` tag at the merge
   commit and publishes the GitHub Release.

Use **Actions → Release → Run workflow** to retry a failed release. The workflow
is idempotent: if the tag and release already exist for that commit, it exits
without changes.

## Security

Do not report security vulnerabilities in a public issue. See
[SECURITY.md](SECURITY.md).
