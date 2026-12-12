# tubectl

CLI and hosted worker for YouTube comment management and AI-powered
automations. `tubectl` fetches video metadata, transcripts, and comments from
the YouTube Data API. The CLI caches them locally; the hosted worker stores
them in Azure SQL and runs on a Container Apps Job every 30 minutes. Replies are
generated through the MLflow gateway with an OpenAI fallback.

The CLI can be used interactively for diagnostics, while the worker handles
scheduled polling and replies. Both share the same YouTube, AI, and prompt
code.

## Prerequisites

| Variable | Required For |
|---|---|
| `OPENAI_API_KEY` | `tubectl ai`, `tubectl bot`, and worker fallback. Optional when MLflow gateway credentials are set |
| `YOUTUBE_CLIENT_ID` | `tubectl auth youtube` (OAuth) |
| `YOUTUBE_CLIENT_SECRET` | `tubectl auth youtube` (OAuth) |
| `MLFLOW_TRACKING_USERNAME` | `tubectl auth mlflow`, `tubectl prompt`, `tubectl trace`, and the worker's AI gateway |
| `MLFLOW_TRACKING_PASSWORD` | `tubectl auth mlflow`, `tubectl prompt`, `tubectl trace`, and the worker's AI gateway |
| `MLFLOW_SERVER_URL` | MLflow gateway, prompt registry, and trace inspection (default `https://sandbox-mlflow.gilmanuel.com`) |
| `DATABASE_URL` | `tubectl worker` (Postgres URL; the hosted worker reads the Key Vault secret `database-url`) |
| `AZURE_CLIENT_ID` | `tubectl worker` (user-assigned managed identity) |
| `AZURE_TENANT_ID` | `tubectl worker` (tenant) |
| `KEY_VAULT_URI` | `tubectl worker` (runtime secrets) |

The hosted worker reads the Postgres URL, YouTube, MLflow, and OpenAI
credentials from Key Vault rather than environment variables. See
[`infra/README.md`](infra/README.md) for the secret names and deployment.
For a local worker without Key Vault, set `DATABASE_URL`, `YOUTUBE_REFRESH_TOKEN`,
and optionally `YOUTUBE_OWNER_REFRESH_TOKEN` as environment variables.

> **Tracing note:** the active code does not export OpenTelemetry traces.
> `tubectl trace` still reads traces already recorded on the MLflow server.
> `MLFLOW_TRACING_ENABLED` has no effect on the current CLI or worker.

## Installation

```bash
# Option 1: Install directly from GitHub (requires Go)
go install github.com/manuelgilm/tubectl@latest

# Option 2: Build from source
make build       # run tests, then compile into ./bin/tubectl
make install     # run tests, then install to $GOPATH/bin/tubectl
```

## Quick Start

```bash
# 1. Initialize the local state directory
tubectl init

# 2. Authenticate with YouTube
export YOUTUBE_CLIENT_ID=...
export YOUTUBE_CLIENT_SECRET=...
tubectl auth youtube

# 3. Register a video
tubectl registry add --video-id dQw4w9WgXcQ --title "Never Gonna Give You Up"

# 4. Get video metadata
tubectl video get --video-id dQw4w9WgXcQ

# 5. Get the transcript
tubectl video get-transcript --video-id dQw4w9WgXcQ

# 6. Fetch comments
tubectl video comments --video-id dQw4w9WgXcQ --max-results 10

# 7. AI-powered reply to a comment
# Use the "id" field from the `video comments` output as --comment-id
export OPENAI_API_KEY=...
tubectl bot answer-comment --video-id dQw4w9WgXcQ --comment-id Ugz... --only-print

# 8. Post the reply (with confirmation prompt)
tubectl bot answer-comment --video-id dQw4w9WgXcQ --comment-id Ug...

# 9. Skip confirmation with --auto-approve
tubectl bot answer-comment --video-id dQw4w9WgXcQ --comment-id Ug... --auto-approve
```

## Hosted worker

The repository also includes a hosted worker that runs every 30 minutes in a
Container Apps Job. It stores videos, comments, transcripts, cursors, reply
jobs, and job runs in Azure SQL, and reads its credentials from Key Vault.

Its video list is baked into the container image from
`registered_videos.yaml`. Changing the list requires rebuilding and redeploying
the image. See [`infra/README.md`](infra/README.md) for the deployment flow and
the `tubectl worker` section below for the runtime behavior.

## State Directory

`tubectl` stores all local state under `~/.tubectl/`:

```
~/.tubectl/
  tubectl.db        # SQLite database (videos, transcripts)
  config.json       # CLI configuration
  auth/             # OAuth tokens and credentials per service
  prompts/          # YAML prompt templates (optional)
```

Created on first use with `tubectl init`.

The hosted worker does not use `~/.tubectl`; it stores application state in
Azure SQL and credentials in Key Vault.

## Command Reference

### `tubectl init`

Creates the `~/.tubectl/` directory tree (config, tubectl.db, auth, prompts).

### `tubectl auth`

Authentication providers for YouTube and MLflow.

```
tubectl auth youtube           # Authenticate interactively (if no valid token exists)
tubectl auth youtube --force   # Force re-authentication even if a token is valid
tubectl auth youtube --owner   # Authenticate as the video-owner account (saves youtube.owner.json)
tubectl auth youtube whoami            # Show which channel the default token belongs to
tubectl auth youtube whoami --owner    # Show which channel the owner token belongs to
tubectl auth mlflow --username <user> --password <pass> [--server-url <url>]
tubectl auth mlflow --username <user> --password <pass> [--server-url <url>] --force
```

**YouTube**: Opens a browser URL, listens for the OAuth callback on a local port, and saves the token to `~/.tubectl/auth/youtube.json` (or `~/.tubectl/auth/youtube.owner.json` with `--owner`). Requires `YOUTUBE_CLIENT_ID` and `YOUTUBE_CLIENT_SECRET` environment variables. Transcript downloads use the owner token when available (see the "Two tokens" section).

The OAuth redirect uses a loopback address on a runtime-selected port. Create an
OAuth client of type **Desktop app**, which supports
`http://127.0.0.1:<port>/callback` without registering every port. If the OAuth
consent screen remains in **Testing**, refresh tokens expire after 7 days;
publish the app or use an Internal app for long-lived tokens.

**MLflow**: Saves credentials to `~/.tubectl/auth/mlflow.json`. Can also use `MLFLOW_TRACKING_USERNAME` and `MLFLOW_TRACKING_PASSWORD` environment variables instead of flags.

### `tubectl registry`

Local SQLite-backed store for videos you want to monitor.

| Subcommand | Flags | Description |
|---|---|---|
| `add` | `--video-id` (required), `--title` | Register a video |
| `list` | — | List all registered videos (JSON) |
| `delete` | `--video-id` (required) | Remove a video from the registry |
| `update` | `--video-id` (required), `--title` | Update a video's title |

Registering the same video twice returns an error. Deleting a non-existent video returns an error.

### `tubectl video`

Fetch data from the YouTube Data API (requires authentication).

| Subcommand | Flags | Description |
|---|---|---|
| `get` | `--video-id` | Video metadata (title, description, channel, published date) |
| `comments` | `--video-id`, `--max-results` (default 20), `--order` (time/relevance) | Comment threads (JSON) |
| `get-transcript` | `--video-id`, `--language` (default en), `--no-cache` | Captions/transcript (cached locally) |
| `comment` | `--video-id`, `--text`, `--auto-approve` | Post a top-level comment on a video |

Transcripts are cached in the local SQLite database (`tubectl.db`). Pass `--no-cache` to skip the cache and always fetch from the API. Transcript downloads authenticate with the owner token when available (see the "Two tokens" section).

### `tubectl comment`

Operations on individual comments.

| Subcommand | Flags | Description |
|---|---|---|
| `get` | `--comment-id` | Comment content, author, date (JSON) |
| `reply` | `--comment-id`, `--text`, `--auto-approve` | Reply to a comment |
| `delete` | `--comment-id`, `--force` | Delete a comment |

### `tubectl ai`

Low-level interaction with the configured LLM backend. When MLflow credentials
are available, requests go to the MLflow gateway; otherwise they go directly to
OpenAI.

| Subcommand | Flags | Description |
|---|---|---|
| `complete` | `--query` (required), `--model` | Send a prompt to the LLM and print the response |

Defaults to `gpt-4o-mini`. With MLflow credentials, `--model` is a gateway
endpoint name; without them it is an OpenAI model.

### `tubectl bot`

YouTube automations powered by AI.

| Subcommand | Flags | Description |
|---|---|---|
| `answer-comment` | `--video-id`, `--comment-id`, `--auto-approve`, `--only-print`, `--prompt-file`, `--prompt-name`, `--model`, `--transcript-language` | Generate an AI reply to a comment and optionally post it |

#### `bot answer-comment` flow

1. Fetches the comment by `--comment-id`
2. Loads the transcript for `--video-id` (SQLite cache or API). Use `--transcript-language` to pick a language (default `en`).
3. Builds a prompt with the comment text and transcript as context
4. Calls the MLflow gateway (or OpenAI when gateway credentials are unavailable) to generate a reply (model defaults to `gpt-4o-mini`; override with `--model`)
5. By default: shows the reply, asks for confirmation, then posts via the YouTube API
6. `--only-print`: just print the reply, don't post
7. `--auto-approve`: skip the confirmation prompt and post immediately
8. `--prompt-file`: use a custom YAML prompt file instead of the default prompt
9. `--prompt-name`: fetch a prompt from the MLflow registry by name (takes precedence over `--prompt-file`)

#### Custom Prompt Files

YAML prompt files should define a `template` string and a `vars` list:

```yaml
template: |
  You are a helpful assistant. Reply to this comment:
  {comment}
  Video context: {transcript}
vars:
  - comment
  - transcript
```

Use with `--prompt-file path/to/prompt.yaml`.

### `tubectl worker`

Runs one scheduled worker cycle against Azure SQL:

```bash
tubectl worker
```

The cycle:

1. Opens Azure SQL with the worker's managed identity, runs embedded migrations
   under an application lock, and starts a `job_runs` row.
2. Loads secrets from Key Vault and refreshes the bot and owner YouTube tokens.
3. Syncs the video list from `registered_videos.yaml`, which is baked into the
   container image.
4. Polls comment threads per video, upserts comments and inline replies,
   advances per-video cursors, and creates reply jobs for new top-level
   comments.
5. For each reply job, loads or fetches the transcript, builds the prompt, calls
   the AI backend, stores the draft, and posts it through the bot account.
6. Records `reply_attempts` and finishes the `job_runs` row.

The reply state machine is:

```text
pending → drafted → posting → posted
                 ↘ failed → pending (retry)
pending → skipped
```

`posting` is written before the YouTube API call. A row left in `posting` is
reconciled against YouTube before retrying, so a crash after posting does not
create a duplicate.

The worker persists:

```text
videos, comments, transcripts, reply_jobs,
reply_attempts, cursors, job_runs
```

See the [worker execution flow](infra/README.md#worker-execution-flow),
[data model](infra/README.md#data-model), and
[cursor semantics](infra/README.md#cursor-semantics) in `infra/README.md`.

`BACKFILL_DAYS` only applies when a video has no cursor. To re-backfill, delete
the cursor:

```sql
DELETE FROM dbo.cursors WHERE scope = 'video:<video-id>';
```

`MAX_PAGES` caps pages per run. When the cap is reached, the cursor is set to
the oldest processed comment, so the next run continues instead of skipping
pages.

Replies are subject to `MAX_REPLIES_PER_RUN` and `MAX_REPLIES_PER_DAY`; adjust
those in `job.tf` if your channel receives more comments.

| Flag | Description |
|---|---|
| `--dry-run` | Generate and store drafts without posting |
| `--migrate-only` | Apply database migrations and exit |
| `--video-id` | Process only one video, for local testing |

Configuration is environment-driven: `DATABASE_URL` (local development),
`AZURE_CLIENT_ID`, `KEY_VAULT_URI`, `MLFLOW_SERVER_URL`, `WORKER_MODEL`,
`PROMPT_NAME`, `BACKFILL_DAYS`, `MAX_PAGES`, `MAX_REPLIES_PER_RUN`,
`MAX_REPLIES_PER_DAY`, `REGISTERED_VIDEOS_FILE`, and `TRANSCRIPT_LANGUAGE`.
The hosted worker reads the Postgres URL from the Key Vault secret
`database-url`. `PROMPT_NAME` is an MLflow prompt reference such as
`sama_bot_system_prompt@champion`; if the MLflow server is unavailable, the
worker falls back to its built-in prompt. See `infra/README.md` for the
deployment flow.

The worker reads the following Key Vault secrets by name:

```text
database-url,
youtube-client-id, youtube-client-secret,
youtube-refresh-token, youtube-owner-refresh-token,
mlflow-username, mlflow-password, openai-api-key
```

### `tubectl prompt`

Query prompts from the MLflow prompt registry.

| Subcommand | Flags | Description |
|---|---|---|
| `list` | — | List all prompts from the MLflow registry (JSON) |
| `get` | `--name` (required) | Get a specific prompt by name (JSON) |

Requires authentication via `tubectl auth mlflow` or `MLFLOW_TRACKING_USERNAME`/`MLFLOW_TRACKING_PASSWORD` environment variables.

### `tubectl trace`

Inspect traces recorded on the MLflow server. Reuses the same credentials as
`tubectl prompt` (`tubectl auth mlflow` or environment variables).

| Subcommand | Flags | Description |
|---|---|---|
| `get <traceID>` | `--trace-id` | Fetch a single trace (state, inputs/outputs previews, tags, per-span attributes and duration) |
| `list` | `--experiment-id` (default `0`), `--experiment` (name), `--max-results` (default 20, max 500) | List recent traces, newest first |

The trace ID is the "request id" shown in the MLflow UI (e.g.
`tr-4bf92f3577b34da6a3ce929d0e0e4736`):

```bash
tubectl trace list
tubectl trace get tr-4bf92f3577b34da6a3ce929d0e0e4736
```

> **Note:** `get` calls the MLflow v3 trace API
> (`/api/3.0/mlflow/traces/get`) to fetch full span data and previews, while
> `list` uses the legacy v2 search API (`/api/2.0/mlflow/traces`) because it
> accepts simple `experiment_ids` query params; the v3 search endpoint requires
> a serialized `locations` payload and offers nothing extra for listing.

### MLflow tracing (legacy)

The active CLI and worker do not export OpenTelemetry traces. The previous
implementation is preserved in `archive/ml-tracing/` and is not wired into the
running commands, so `MLFLOW_TRACING_ENABLED` has no effect.

`tubectl trace` still reads traces that already exist on the MLflow server; see
the `tubectl trace` section above.

## Output Format

Data-fetching commands such as `video get`, `video comments`, `comment get`,
`registry list`, and `prompt list/get` return JSON to stdout. Command output
that is inherently text — `get-transcript`, `ai complete`, `bot answer-comment`,
`comment reply`, `worker`, and `trace` — is printed as text. Status and warning
messages go to stderr, so you can redirect JSON output to a file:

```bash
tubectl video get --video-id dQw4w9WgXcQ > video.json
```

### Example outputs

`tubectl video get --video-id dQw4w9WgXcQ`:

```json
{
  "id": "dQw4w9WgXcQ",
  "snippet": {
    "title": "Rick Astley - Never Gonna Give You Up",
    "description": "The official video for \"Never Gonna Give You Up\".",
    "publishedAt": "2009-10-25T06:57:33Z",
    "channelId": "UCuAXFkgsw1L7xaCfnd5JJOw"
  }
}
```

`tubectl video comments --video-id dQw4w9WgXcQ --max-results 2`:

```json
[
  {
    "id": "Ugz_abc123",
    "snippet": {
      "videoId": "dQw4w9WgXcQ",
      "topLevelComment": {
        "snippet": {
          "authorDisplayName": "Viewer1",
          "textDisplay": "Great video!",
          "publishedAt": "2026-07-13T10:00:00Z"
        }
      }
    }
  }
]
```

`tubectl video get-transcript --video-id dQw4w9WgXcQ` (transcript lines printed to stdout with timestamps; cache status goes to stderr):

```
[00:00] We're no strangers to love
[00:03] You know the rules and so do I
[00:06] A full commitment's what I'm thinking of
```

`tubectl registry list`:

```json
[
  {
    "ID": "dQw4w9WgXcQ",
    "Title": "Rick Astley - Never Gonna Give You Up",
    "Description": "",
    "ChannelID": "UCuAXFkgsw1L7xaCfnd5JJOw",
    "PublishedAt": "2009-10-25T06:57:33Z",
    "RegisteredAt": "2026-07-13T12:00:00Z",
    "UpdatedAt": "2026-07-13T12:00:00Z"
  }
]
```

## Automation

Comment replies are handled exclusively by the hosted Container Apps worker.
There is no GitHub Actions reply workflow. See the `tubectl worker` section and
[`infra/README.md`](infra/README.md) for the deployment and runtime flow.

### Release workflow

Releases are driven by the `version` file at the repository root. Merging a
change to `version` into `main` makes `.github/workflows/release.yaml` create
the `v<version>` tag at the merge commit, build `tubectl`, and publish the
GitHub Release. Manually pushed tags do not trigger a release; use
**Actions → Release → Run workflow** to retry.

## Two tokens

The automation uses two separate YouTube accounts:

- **Default/bot token** (`~/.tubectl/auth/youtube.json`): the bot channel that
  reads and answers comments. In the hosted worker it is the Key Vault secret
  `youtube-refresh-token`.
- **Owner token** (`~/.tubectl/auth/youtube.owner.json`): the account that owns
  your videos. The `captions.download` API is **owner-only**, so transcript
  downloads must use it; with the wrong account they return HTTP 403. In the
  hosted worker it is the Key Vault secret `youtube-owner-refresh-token`.

The hosted worker stores the full token JSON (or a bare refresh token) in Key
Vault.

`get-transcript`, `answer-comment` (transcript context), and the worker's
transcript step use the owner token when present. If it is missing, they fall
back to the default token and print a warning.

To set it up:

1. Run `tubectl auth youtube --owner` while logged in as the owner account.
2. For the hosted worker, store the token file in Key Vault:

   ```bash
   az keyvault secret set \
     --vault-name <vault> \
     --name youtube-owner-refresh-token \
     --file ~/.tubectl/auth/youtube.owner.json
   ```

3. Verify: `tubectl auth youtube whoami --owner` should print your videos'
   channel.

## Makefile Targets

| Target | Description |
|---|---|
| `make build` | Run tests, then compile into `./bin/tubectl` |
| `make install` | Run tests, then install to `$GOPATH/bin/tubectl` |
| `make test` | Run all tests (`go test ./...`) |
| `make clean` | Remove `./bin/` |

## Troubleshooting

### `init` not run

If you see errors about missing config or database files, run `tubectl init` first to create the `~/.tubectl/` directory tree.

### OAuth token expired

`tubectl` automatically refreshes expired tokens when making API calls, but the refresh requires `YOUTUBE_CLIENT_ID` and `YOUTUBE_CLIENT_SECRET` to be set in the environment. If refresh fails, re-authenticate with `tubectl auth youtube --force`.

### Hosted worker cannot log in to Azure SQL

> **Note:** the worker now uses Postgres. This section is retained only for the
> legacy Azure SQL deployment and will be removed with the SQL infrastructure.

If the error is:

```text
Login failed for user '...'.
Reason: Azure Active Directory only authentication is enabled.
```

the client is attempting SQL authentication instead of sending an Entra token.
The worker must use the `azuread` connector with
`fedauth=ActiveDirectoryManagedIdentity`; the plain `sqlserver` driver ignores
`fedauth`. Rebuild the worker image with the current code.

If the error is:

```text
Login failed for user '<token-identified principal>'.
```

the token is being sent but no database user matches it. Verify the user in the
`tubectl` database:

```sql
SELECT name, type_desc, CONVERT(varchar(85), sid, 1) AS sid
FROM sys.database_principals
WHERE name = 'tubectl-prod-worker-id';
```

Recreate it as the Entra admin if needed:

```sql
CREATE USER [tubectl-prod-worker-id] FROM EXTERNAL PROVIDER;
ALTER ROLE db_datareader ADD MEMBER [tubectl-prod-worker-id];
ALTER ROLE db_datawriter ADD MEMBER [tubectl-prod-worker-id];
ALTER ROLE db_ddladmin   ADD MEMBER [tubectl-prod-worker-id];
```

### Worker finds no comments

`comments = 0` and `job_runs.processed = 0` usually mean there are no top-level
comments inside the backfill window. `BACKFILL_DAYS` defaults to 7 and only
applies when the video has no cursor.

- For an old video, increase `BACKFILL_DAYS` in `job.tf` or with
  `az containerapp job update --set-env-vars BACKFILL_DAYS=...`.
- Delete the cursor to force a new scan:
  ```sql
  DELETE FROM dbo.cursors WHERE scope = 'video:<video-id>';
  ```
- Check `MAX_PAGES`; the worker continues from the oldest processed comment on
  the next run when it reaches the cap.

### Key Vault secret failures

A `404 SecretNotFound` means the secret name is missing. The worker requires:

```text
youtube-client-id
youtube-client-secret
youtube-refresh-token
```

Optional secrets:

```text
youtube-owner-refresh-token
mlflow-username
mlflow-password
openai-api-key
```

A `403 Forbidden` usually means the worker identity's `Key Vault Secrets
Officer` assignment has not propagated yet, or the job is using the wrong
`AZURE_CLIENT_ID`.

### Transcript not available

Not all YouTube videos have captions enabled. `tubectl` attempts the OAuth-authenticated caption download first, then falls back to the public timedtext endpoint. If both fail, the transcript is reported as unavailable and the CLI command or worker continues without transcript context.

### Caption download returns 403 / "forbidden"

The caption download endpoint is owner-only. If the token used belongs to a different account than the one that uploaded the video, YouTube returns HTTP 403. Run `tubectl auth youtube whoami --owner` to check which channel the owner token belongs to, and set it up with `tubectl auth youtube --owner` as described in the "Two tokens" section above.

### Caption download returns empty body

The public timedtext endpoint can return an empty body from datacenter IPs (PO-token bot protection). For videos you own, the OAuth-authenticated caption download (owner token) avoids this.

### Traces not appearing in MLflow

The active CLI and worker do not export traces. The old tracing implementation
is archived under `archive/ml-tracing/`; `MLFLOW_TRACING_ENABLED` has no effect.
`tubectl trace` only reads traces that another process has already recorded.

## Open Core

`tubectl` is open core:

- **Public (this repository):** the CLI, core packages, single-tenant worker,
  and documentation, licensed under Apache-2.0. You can self-host it for your
  own channel.
- **Cloud (separate, private):** the hosted multi-tenant service, managed
  knowledge bases, approval inbox, analytics, integrations, and billing.

| Capability | Self-hosted | Cloud |
|---|---|---|
| CLI and single-channel worker | Yes | Yes |
| Local product-document context | Yes | Yes |
| Multi-channel / multi-tenant | No | Yes |
| Managed knowledge bases and retrieval | No | Yes |
| Web approval inbox | No (CLI `--dry-run`) | Yes |
| Analytics and conversion tracking | No | Yes |
| Store integrations (Shopify, Gumroad, Stripe) | No | Yes |
| Billing, SLA, and support | No | Yes |

Contributions to the public core are welcome under the
[Contributor License Agreement](CLA.md). See
[CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).

The "tubectl" name and logo are covered by the
[trademark policy](TRADEMARK.md).

## License

Licensed under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for
attribution.
