# Commands

| Command | Description |
|---|---|
| `tubectl init` | Creates `~/.tubectl/` directory tree |
| `tubectl auth` | YouTube and MLflow authentication |
| `tubectl registry` | Manage video registrations (local SQLite) |
| `tubectl video` | Operations with videos |
| `tubectl comment` | Operations with comments |
| `tubectl ai` | Interact with LLMs (MLflow gateway or OpenAI) |
| `tubectl bot` | YouTube automations powered by AI |
| `tubectl worker` | Scheduled Postgres worker (poll comments, reply) |
| `tubectl prompt` | Query the MLflow prompt registry |
| `tubectl trace` | Inspect traces recorded on the MLflow server |

## auth

### YouTube

`tubectl auth youtube [--force] [--owner]`

OAuth login. Use `--force` to re-authenticate even if a valid token exists.
Use `--owner` to authenticate as the video-owner account instead: the token is
saved to `~/.tubectl/auth/youtube.owner.json` and used only for transcript
downloads (see README "Two tokens" section).

`tubectl auth youtube whoami [--owner]`

Print the channel ID and title for the default token, or with `--owner` for the
owner token. Use it to confirm which account a token belongs to.

Create the OAuth client as a **Desktop app**; it supports the loopback redirect
on a runtime-selected port.

### MLflow

`tubectl auth mlflow --username <user> --password <pass> [--server-url <url>] [--force]`

Saves MLflow basic-auth credentials to `~/.tubectl/auth/mlflow.json`. The same
credentials are used by the AI gateway, `tubectl prompt`, and `tubectl trace`.

## registry

| Subcommand | Flags | Description |
|---|---|---|
| `add` | `--video-id` (req), `--title` | Register a video. Returns an error if already registered |
| `list` | — | List all registered videos (JSON) |
| `delete` | `--video-id` (req) | Remove a video from the registry |
| `update` | `--video-id` (req), `--title` (req) | Update a registered video's title |

## video

| Subcommand | Flags | Description |
|---|---|---|
| `get` | `--video-id` (req) | Video metadata (title, description, channel, date) |
| `comments` | `--video-id` (req), `--max-results`, `--order` (`time`/`relevance`) | Comment threads (JSON). Default `--max-results`: 20 |
| `get-transcript` | `--video-id` (req), `--language`, `--no-cache` | Captions/transcript, cached in SQLite. Default language: `en` |
| `comment` | `--video-id` (req), `--text` (req), `--auto-approve` | Post a top-level comment on a video |

## comment

| Subcommand | Flags | Description |
|---|---|---|
| `get` | `--comment-id` (req) | Comment content, author, date (JSON) |
| `reply` | `--comment-id` (req), `--text` (req), `--auto-approve` | Reply to a comment |
| `delete` | `--comment-id` (req), `--force` | Delete a comment |

## ai

`tubectl ai complete --query <text> [--model <model>]`

Send a raw prompt to the configured LLM backend. With MLflow credentials, the
request goes to the MLflow gateway and `--model` is a gateway endpoint name;
without them it goes directly to OpenAI and `--model` is an OpenAI model.
Default model: `gpt-4o-mini`.

## bot

`tubectl bot answer-comment --video-id <id> --comment-id <id> [--auto-approve] [--only-print] [--prompt-file <path>] [--prompt-name <name>] [--model <model>] [--transcript-language <lang>]`

Generate an AI reply to a comment using the video transcript as context, then
optionally post it. The AI backend is the MLflow gateway when credentials are
available, with an OpenAI fallback.

- By default: shows the reply and prompts for confirmation before posting
- `--auto-approve`: skip confirmation, post immediately
- `--only-print`: generate the reply but do not post
- `--prompt-file`: use a custom YAML prompt template instead of the default
- `--prompt-name`: fetch a prompt from the MLflow registry by name (takes precedence over `--prompt-file`; templates may use `{{comment}}`/`{{transcript}}` or `{comment}`/`{transcript}`. The comment placeholder becomes a marker in the system prompt, and the comment is sent as the user message)
- `--model`: gateway endpoint or OpenAI model
- `--transcript-language`: transcript language (default `en`)

## worker

`tubectl worker [--dry-run] [--migrate-only] [--video-id <id>]`

Runs one worker cycle:

1. Connects to Postgres with `DATABASE_URL` and applies migrations.
2. Reads the video list from `registered_videos.yaml`, baked into the image.
3. Polls comment threads per video and updates `comments` and `cursors`.
4. Drafts a reply for every new top-level comment from another author.
5. Posts the reply, unless `--dry-run` is set.

The Container Apps Job schedule controls how often it runs. The worker reads its
runtime credentials from Key Vault and stores all state in Postgres.

- `--dry-run`: generate and store drafts without posting
- `--migrate-only`: apply database migrations and exit
- `--video-id`: process only one video, for local testing

See `infra/README.md` for the execution flow, data model, and cursor semantics.

## prompt

| Subcommand | Flags | Description |
|---|---|---|
| `list` | — | List prompts from the MLflow registry (JSON) |
| `get` | `--name` (req, supports `name@alias`) | Get a prompt by name (JSON) |

Requires MLflow credentials via `tubectl auth mlflow` or
`MLFLOW_TRACKING_USERNAME` / `MLFLOW_TRACKING_PASSWORD`.

## trace

Inspect traces already recorded on the MLflow server. The active CLI and worker
do not export traces; this command is read-only.

| Subcommand | Flags | Description |
|---|---|---|
| `get <traceID>` | `--trace-id` | Fetch a single trace (state, previews, tags, spans) |
| `list` | `--experiment-id` (default `0`), `--experiment <name>`, `--max-results` (default 20, max 500) | List recent traces, newest first |

The trace ID is the MLflow request id (e.g.
`tr-4bf92f3577b34da6a3ce929d0e0e4736`):

```bash
tubectl trace list
tubectl trace get tr-4bf92f3577b34da6a3ce929d0e0e4736
```

> **Note:** Both commands use the MLflow v3 trace API: `get` calls
> `/api/3.0/mlflow/traces/get` for full span data and previews, and `list`
> calls `/api/3.0/mlflow/traces/search` with a `locations` payload.

## Notes

- Data-fetching commands such as `video get`, `video comments`, `comment get`,
  `registry list`, and `prompt list/get` return JSON to stdout.
- Command output that is inherently text — `get-transcript`, `ai complete`,
  `bot answer-comment`, `comment reply`, `worker`, and `trace` — is printed as
  text. Status and warning messages go to stderr.
- `tubectl init` creates `~/.tubectl/`. Other local commands create it on demand
  if missing.
- Local directory structure:

```text
~/.tubectl/
  tubectl.db          SQLite database (videos, transcripts)
  auth/               stored credentials per service
  config.json         CLI configuration
  prompts/            YAML prompt templates (optional)
```

- The hosted worker does not use `~/.tubectl`; it stores application state in
  Postgres and credentials in Key Vault.

## Prerequisites

| Variable | Required for |
|---|---|
| `YOUTUBE_CLIENT_ID` + `YOUTUBE_CLIENT_SECRET` | `tubectl auth youtube` |
| `OPENAI_API_KEY` | `tubectl ai` and `tubectl bot` fallback |
| `MLFLOW_TRACKING_USERNAME` + `MLFLOW_TRACKING_PASSWORD` | MLflow gateway, `tubectl prompt`, `tubectl trace` |
| `MLFLOW_SERVER_URL` | MLflow gateway / prompt / trace server |
| `PROMPT_NAME` | Worker's MLflow prompt reference (for example `sama_bot_system_prompt@champion`) |
| `DATABASE_URL` | `tubectl worker` (the hosted worker uses the Key Vault secret `database-url`) |
| `AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, `KEY_VAULT_URI` | hosted worker |
