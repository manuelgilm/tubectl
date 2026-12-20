# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.0] - 2026-12-20

### Added

- Worker and CLI send replies as a chat request with two messages: a system
  message (persona, rules, and transcript) and a user message carrying the
  viewer comment.
- `reply_attempts.prompt_text` records both the system prompt and the viewer
  comment (under a `[user]` section) for auditability.
- Prompt templates accept both MLflow-style (`{{comment}}`, `{{transcript}}`)
  and local-style (`{comment}`, `{transcript}`) placeholders.
- Worker unit tests for config loading, helpers, prompt fallback, and LLM
  gateway fallback.

### Changed

- Migrated the MLflow client to the shared
  [`mlflow-go`](https://github.com/manuelgilm/mlflow-go) v0.5.1 library.
- `tubectl trace list` uses the MLflow V3 `traces/search` endpoint and
  `tubectl trace get` uses V3 `traces/get`.
- MLflow CLI credentials and the auth provider moved to `internal/mlflowauth`.
- Documentation refreshed for Postgres, the CI pipeline, prompt placeholders,
  and cursor examples.

### Fixed

- MLflow double-brace prompt placeholders were not rendered.
- Replies to deleted comments were retried indefinitely; a YouTube 404 now
  marks the reply job as `skipped`.
- Trace commands failed due to swapped MLflow client arguments, and trace span
  decoding failed on MLflow's string status codes and snake_case span
  attributes.
- Trace errors no longer include MLflow credentials in URLs.

### Removed

- Legacy SQL Server storage package (`internal/storage/sqlserver`), migrations,
  and the `go-mssqldb` dependency.

## [0.2.0] - 2026-12-12

### Added

- PostgreSQL repository and embedded migrations; the worker persists jobs,
  comments, transcripts, and cursors in Postgres/Neon.
- Worker prompt registry selection through `PROMPT_NAME` (configured via
  Terraform).
- Gateway-to-OpenAI fallback policy for LLM calls.
- Open-core licensing (Apache-2.0), CLA, trademark, and security documentation.
- CI checks for tests, lint, workflow validation, and vulnerability scanning,
  with the worker image build gated on CI and security.
- Release workflow driven by the `version` file.

### Changed

- Worker persistence switched from Azure SQL to PostgreSQL.
- The registered demo video list is baked into the worker image.

### Fixed

- Handled previously ignored errors in the CLI and worker.
- Trimmed unused formatting and simplified YouTube token existence checks.

### Removed

- Azure SQL Server storage and deployment resources.

## [0.1.4] - 2026-12-05

### Changed

- Synced the command reference with current CLI behavior.

## [0.1.3] - 2026-12-05

### Changed

- Removed the legacy GitHub Actions reply workflow.
- Removed the repository transcript cache from the CLI.

### Documentation

- Removed legacy reply-automation references.

## [0.1.2] - 2026-12-05

### Documentation

- Explained cursor and backfill semantics.
- Added the worker data model diagram.
- Aligned the README with the hosted worker architecture.

## [0.1.1] - 2026-12-04

### Fixed

- Worker managed-identity authentication now uses the Azure AD connector.

## [0.1.0] - 2026-12-03

### Added

- Hosted worker that polls YouTube comments and replies to new top-level
  comments.
- Scheduled job configuration with the video registry baked into the image.
- Initial Azure SQL schema and repository layer for the worker.

## Early releases (0.0.x)

Initial CLI development (August–December 2026): YouTube OAuth authentication
and `whoami`, video registry, transcript download and caching (owner token and
public caption fallback), MLflow prompt registry references (`name@alias`),
gateway-to-OpenAI fallback, Docker image publishing, and early Azure
infrastructure. See the
[0.0.x releases](https://github.com/manuelgilm/tubectl/releases?q=v0.0) for
details.

[Unreleased]: https://github.com/manuelgilm/tubectl/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/manuelgilm/tubectl/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/manuelgilm/tubectl/compare/v0.1.4...v0.2.0
[0.1.4]: https://github.com/manuelgilm/tubectl/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/manuelgilm/tubectl/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/manuelgilm/tubectl/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/manuelgilm/tubectl/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/manuelgilm/tubectl/compare/v0.0.16...v0.1.0
