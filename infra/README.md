# Infrastructure

Terraform for the hosted `tubectl` worker. Everything here is designed to fit
inside Azure's free allowances for a single-user deployment.

```text
GitHub Actions ──OIDC──▶ Azure
                          ├── Resource group
                          ├── Azure SQL (free tier, Entra-only auth)
                          │     comments, replies, cursors, transcripts, job state
                          ├── Key Vault
                          │     YouTube + MLflow + OpenAI credentials
                          └── Container Apps Job
                                runs the Go worker every 30 minutes
```

## What gets created

| Resource | Purpose | Free-tier note |
|---|---|---|
| Storage account + `tfstate` container | Terraform state | Pennies per month |
| Entra app + GitHub OIDC federation | Keyless CI deploys | Free |
| Application resource group | Holds the app resources | Free |
| Azure SQL server + database | Messages, replies, transcripts, state | 100k vCore-s, 32 GB/month |
| Key Vault | Runtime secrets | Pennies per 10k operations |
| Log Analytics workspace | Job logs | Low volume |
| Container Apps environment + job | Scheduled worker | Within the 180k vCPU-s grant |

The region defaults to `eastus`. For this stack, regional price differences are
negligible and the free grants are region-independent. Pick the region closest
to you if latency to your local tooling matters more than a few cents.

Azure SQL is not available in every region for every subscription type. Some
subscriptions get `ProvisioningDisabled` in `eastus`. Use `sql_location` to put
SQL in an allowed region while the rest of the stack stays in `location`:

```hcl
location     = "eastus"
sql_location = "centralus"
```

The free-tier SQL region is locked for the subscription after the first free
database, and it cannot be changed later.

## Layout

```text
infra/
├── bootstrap/          # run once: state storage + GitHub identity
└── envs/prod/          # SQL, Key Vault, Container Apps Job
```

Bootstrap keeps local state. It exists because the remote backend must exist
before `terraform init` can use it.

## Prerequisites

- Terraform >= 1.9
- Azure CLI, logged in with permission to create resource groups and role
  assignments (`Owner` or `User Access Administrator` at subscription scope),
  and allowed to create Entra applications (or holding `Application
  Administrator`)
- `sqlcmd` (go-sqlcmd) for the one-time database user creation
- A container image published to a registry the job can pull anonymously, for
  example a public GHCR package

Select the subscription Terraform should use:

```bash
az login
export ARM_SUBSCRIPTION_ID=$(az account show --query id -o tsv)
```

## 1. Bootstrap

```bash
cd infra/bootstrap
cp terraform.tfvars.example terraform.tfvars   # optional; defaults are fine
terraform init
terraform apply
```

Record the outputs:

```bash
terraform output
```

You need `state_resource_group_name`, `state_storage_account_name`,
`app_resource_group_name`, `client_id`, `tenant_id`, and `subscription_id`.

This creates:

- The state storage account with shared-key access disabled and 30-day blob
  versioning/retention.
- The application resource group.
- An Entra application with federated credentials for `refs/heads/main` and the
  `prod` GitHub Environment. No client secret exists.
- `Contributor` and `User Access Administrator` on the application resource
  group, scoped to that group rather than the subscription.
- Blob data access to the state account for both the deploy identity and the
  operator who ran bootstrap.
- Registration of the Azure resource providers this stack needs.

## 2. Configure and apply production

```bash
cd infra/envs/prod
cp backend.hcl.example backend.hcl
# fill in resource_group_name and storage_account_name from bootstrap
cp terraform.tfvars.example terraform.tfvars
# fill in resource_group_name, sql_admin_login, sql_admin_object_id, worker_image
terraform init -backend-config=backend.hcl
terraform plan
terraform apply
```

`sql_admin_object_id` is your own Entra object ID (or an admin group):

```bash
az ad signed-in-user show --query id -o tsv
```

The SQL server is configured with **Entra-only authentication**. No SQL
password exists anywhere.

If Azure SQL is restricted in your `location`, set `sql_location` in
`terraform.tfvars` to an allowed region:

```hcl
location     = "eastus"
sql_location = "centralus"
```

`sql_location` only affects the SQL server and database. Key Vault and
Container Apps stay in `location`.

If a previous failed apply left the generated SQL server name reserved in
another region, set `sql_server_name` to a new globally unique name:

```hcl
sql_server_name = "tubectl-prod-sql-br1"
```

The name must be 3–63 lowercase letters, numbers, or hyphens, and must start
and end with a letter or number.

## 3. Create the database user for the worker

The worker connects with its user-assigned managed identity. Grant it access
once, as the Entra admin.

The SQL firewall only admits Azure-internal traffic by default. If you run
`sqlcmd` from your laptop, add your current IP temporarily:

```bash
MY_IP=$(curl -s https://api.ipify.org)
az sql server firewall-rule create \
  --resource-group "$(terraform output -raw resource_group_name)" \
  --server "$(terraform output -raw sql_server_name)" \
  --name operator-temp \
  --start-ip-address "$MY_IP" --end-ip-address "$MY_IP"
```

Alternatively run the statement from Azure Cloud Shell, which is covered by the
Azure-services firewall rule. Remove the temporary rule when finished.

```bash
SQL_SERVER=$(terraform output -raw sql_server_fqdn)
DB=$(terraform output -raw sql_database_name)
IDENTITY=$(terraform output -raw worker_identity_name)

sqlcmd -S "$SQL_SERVER" -d "$DB" --authentication-method ActiveDirectoryAzCli -Q "
CREATE USER [$IDENTITY] FROM EXTERNAL PROVIDER;
ALTER ROLE db_datareader ADD MEMBER [$IDENTITY];
ALTER ROLE db_datawriter ADD MEMBER [$IDENTITY];
ALTER ROLE db_ddladmin   ADD MEMBER [$IDENTITY];
"
```

`db_ddladmin` is included because the worker runs schema migrations at startup
for now. Once migrations move to a separate job, remove it and keep only
`db_datareader`/`db_datawriter` for the worker.

If the command fails with a token error, sign in again with `az login` and
retry. Role assignments and the Entra user can take a few minutes to propagate.

The database is created empty. The worker owns the schema through its
migrations; there is intentionally no duplicated `schema.sql` here to drift
from the Go migration code.

Migrations are expected to run from the worker at startup under a database
lease. If you later split migrations into their own job, the same identity is
sufficient.

## 4. Set secrets

Terraform creates the vault but never the values. Set them once:

```bash
KV=$(terraform output -raw key_vault_name)

az keyvault secret set --vault-name "$KV" --name youtube-client-id         --value "..."
az keyvault secret set --vault-name "$KV" --name youtube-client-secret     --value "..."
az keyvault secret set --vault-name "$KV" --name youtube-refresh-token     --value "..."
az keyvault secret set --vault-name "$KV" --name youtube-owner-refresh-token --value "..."
az keyvault secret set --vault-name "$KV" --name mlflow-username           --value "..."
az keyvault secret set --vault-name "$KV" --name mlflow-password           --value "..."
az keyvault secret set --vault-name "$KV" --name openai-api-key            --value "..."
az keyvault secret set --vault-name "$KV" --name database-url              --value "postgres://..."
```

The worker reads these by name using its managed identity. For the two refresh
tokens, `--file ~/.tubectl/auth/youtube.json` (and
`youtube.owner.json`) is usually easier than passing the JSON with `--value`.
If CI applies Terraform and you apply from your laptop, set
`operator_object_id` to your own object ID so you have `Key Vault Secrets
Officer` on the vault.

The worker identity has write access to the vault, but the current code does
**not** persist rotated refresh tokens. If Google rotates one, update the secret
manually. You can reduce the identity to `Key Vault Secrets User` if you do not
plan to add write-back.

## 5. Worker image

Pushing a Go change, a migration change, or a `registered_videos.yaml` change
to `main` runs `.github/workflows/worker-image.yml`:

1. `go test ./...` and `go vet ./...`
2. Builds the root `Dockerfile`
3. Pushes `ghcr.io/<owner>/tubectl-worker:sha-<full-sha>` and `:latest`
4. Smoke-tests the image on pull requests (build only, no push)

The worker syncs `registered_videos.yaml` (copied into the image), polls comment
threads per video, stores comments, cursors, and transcripts in Postgres, and
drafts and posts replies. Its schedule and limits live in `job.tf`.

The worker loads its system prompt from the MLflow prompt registry using
`PROMPT_NAME` (for example `sama_bot_system_prompt@champion`). If the MLflow
server is unavailable or the prompt cannot be fetched, it falls back to the
built-in prompt in `internal/prompting/bot.go`.

Because the YAML is baked into the image, changing the video list requires a new
image build and deployment; editing the file in the repository alone is not
enough.

GHCR packages are **private by default**. Set the package visibility to public
once in the GitHub package settings; the Container Apps Job has no registry
credentials and pulls anonymously. Use the SHA tag for deployments; `latest` is
only a convenience alias.

Local build and smoke test:

```bash
docker build -t tubectl-worker:local .
docker run --rm --entrypoint /tubectl tubectl-worker:local worker --help
```

Running a real cycle locally requires `DATABASE_URL` and either Key Vault or
the credential environment variables.
Use `--migrate-only` to create the schema and `--dry-run` to avoid posting.
When running from the repository, set
`REGISTERED_VIDEOS_FILE=registered_videos.yaml` because the default path exists
only inside the image.

### Worker execution flow

```mermaid
sequenceDiagram
    autonumber
    participant S as ACA Job schedule
    participant W as Worker
    participant KV as Key Vault
    participant G as Google OAuth
    participant DB as Azure SQL
    participant YT as YouTube API
    participant AI as MLflow gateway or OpenAI
    participant LOG as Log Analytics

    S->>W: Trigger execution (/tubectl worker)
    W->>KV: Read secrets via managed identity
    KV-->>W: YouTube, MLflow, OpenAI credentials
    W->>G: Refresh bot and owner access tokens
    G-->>W: Access tokens
    W->>YT: channels.list(mine=true)
    YT-->>W: Bot channel ID
    W->>DB: Connect via Azure AD connector (managed identity)
    W->>DB: Run migrations under sp_getapplock
    W->>DB: Start job_run
    W->>W: Read /registered_videos.yaml
    W->>DB: Upsert videos, disable removed ones

    loop Each enabled video
        W->>DB: Load cursor
        W->>YT: commentThreads.list (bot token)
        YT-->>W: Threads and inline replies
        W->>DB: Upsert comments
        W->>DB: Ensure reply_jobs for new top-level comments
        W->>DB: Advance cursor
    end

    loop Each reply job (capped)
        W->>DB: Load comment
        W->>DB: Load transcript
        opt Transcript missing
            W->>YT: captions.list + captions.download (owner token)
            YT-->>W: Caption track
            W->>DB: Save transcript
        end
        W->>AI: Generate reply
        AI-->>W: Draft
        W->>DB: Save draft + reply_attempt
        alt dry-run
            Note over W: Stop before posting
        else Auto-post
            W->>DB: state = posting
            W->>YT: comments.insert (bot token)
            YT-->>W: posted_id
            W->>DB: state = posted
            W->>DB: Save reply_attempt
        end
    end

    W->>DB: Finish job_run
    W-->>LOG: Structured JSON logs
    Note over W,DB: Idempotency from comments.id, reply_jobs.comment_id, posting state, and posted_id
    Note over W: Limits: BACKFILL_DAYS, MAX_PAGES, MAX_REPLIES_PER_RUN, MAX_REPLIES_PER_DAY
```

### Data model

```mermaid
erDiagram
    videos ||--o{ comments : has
    videos ||--o{ transcripts : has
    comments ||--o| reply_jobs : one_per_comment
    comments ||--o{ reply_attempts : audits

    videos {
        varchar id PK
        nvarchar title
        nvarchar description
        varchar channel_id
        datetime2 published_at
        varchar transcript_status
        bit enabled
        datetime2 registered_at
        datetime2 updated_at
    }

    comments {
        varchar id PK
        varchar video_id FK
        varchar parent_id
        varchar author_channel_id
        nvarchar author_name
        nvarchar body
        datetime2 published_at
        datetime2 updated_at
        bit is_ours
        datetime2 discovered_at
        datetime2 deleted_at
    }

    transcripts {
        varchar video_id PK, FK
        varchar language PK
        nvarchar content
        char content_sha256
        varchar source
        varchar track_kind
        varchar caption_id
        datetime2 fetched_at
    }

    reply_jobs {
        varchar comment_id PK, FK
        varchar state
        nvarchar draft
        varchar posted_id UK
        datetime2 posted_at
        varchar model
        varchar prompt_ref
        int attempts
        datetime2 next_attempt_at
        nvarchar last_error
        datetime2 created_at
        datetime2 updated_at
    }

    reply_attempts {
        bigint id PK
        varchar comment_id FK
        int attempt_no
        varchar state
        varchar model
        varchar prompt_ref
        nvarchar prompt_text
        nvarchar draft
        nvarchar error_message
        datetime2 created_at
    }

    cursors {
        varchar scope PK
        datetime2 last_published_at
        varchar last_comment_id
        datetime2 updated_at
    }

    job_runs {
        bigint id PK
        uniqueidentifier run_id UK
        varchar job_name
        datetime2 started_at
        datetime2 finished_at
        varchar status
        int processed
        int posted
        int failed
        nvarchar error_message
    }

    schema_migrations {
        int version PK
        nvarchar name
        datetime2 applied_at
    }
```

Relationship notes:

- `videos` → `comments`: enforced FK on `comments.video_id`.
- `videos` → `transcripts`: enforced FK with `ON DELETE CASCADE`.
- `comments` → `reply_jobs`: `reply_jobs.comment_id` is both PK and FK, so at
  most one automated reply job exists per comment.
- `comments` → `reply_attempts`: audit history; multiple attempts per comment.
- `comments.parent_id` is a logical self-reference, not a database FK. It is
  null for top-level comments.
- `reply_jobs.posted_id` is a YouTube comment ID, not a row in `comments`. It is
  uniquely indexed when not null.
- `cursors.scope` is `video:<video-id>` today and has no FK.
- `job_runs` and `schema_migrations` are standalone.

Indexes:

```text
comments(video_id, published_at DESC, id DESC)
comments(parent_id)
comments(author_channel_id)
videos(enabled)
reply_jobs(state)
reply_jobs(posted_id) UNIQUE WHERE posted_id IS NOT NULL
reply_attempts(comment_id, created_at DESC)
job_runs(run_id) UNIQUE
job_runs(started_at DESC)
transcripts(video_id, language) PRIMARY KEY
```

`schema_migrations` is created by the Go migration runner, not by
`0001_init.sql`.

### Cursor semantics

`cursors` is the worker's durable “how far have I read this video?” marker. It
replaces the fixed time-window polling used by the legacy GitHub Action.

| Column | Meaning |
|---|---|
| `scope` | Polling stream identifier. Today: `video:<video-id>` |
| `last_published_at` | Timestamp of the last top-level comment processed |
| `last_comment_id` | Tie-breaker for comments in the same second |
| `updated_at` | Last time the cursor moved |

The cursor is a tuple `(last_published_at, last_comment_id)`, not a YouTube page
token. Page tokens expire; the tuple is stable.

The stop test is:

```text
published_at > cursor.last_published_at
OR
(published_at = cursor.last_published_at
 AND comment_id > cursor.last_comment_id)
```

The comment ID is only a tie-breaker. Timestamps are `datetime2(0)`, so several
comments can share a second; without the ID the worker could skip one or process
it forever.

```mermaid
flowchart TD
    A[Start polling a video] --> B{Cursor exists?}

    B -- No --> C[No previous progress<br/>cutoff = now - BACKFILL_DAYS]
    B -- Yes --> D[Resume from stored cursor<br/>last_published_at + last_comment_id]

    C --> E[commentThreads.list<br/>order=time, maxResults=100]
    D --> E

    E --> F{Thread newer than cursor<br/>and within cutoff?}

    F -- No --> G[Stop paging]
    F -- Yes --> H[Upsert comment<br/>and inline replies]

    H --> I[Ensure reply_job<br/>for new top-level comment]
    I --> J[Track newest and oldest<br/>processed comments]

    J --> K{More pages and<br/>page below MAX_PAGES?}

    K -- Yes --> E
    K -- No --> L{Stopped by MAX_PAGES<br/>with another page available?}

    L -- No --> M[Set cursor = newest processed]
    L -- Yes --> N[Set cursor = oldest processed<br/>continuation pointer for next run]

    G --> O[Poll complete]
    M --> O
    N --> O
```

| Situation | Cursor result |
|---|---|
| Pages exhausted naturally | Newest processed comment |
| `MAX_PAGES` reached | Oldest processed comment, so the next run continues |
| No comments inside the backfill window | No cursor row |
| YouTube request fails | Cursor unchanged; retry next run |
| Worker crashes after upserts | Cursor unchanged; reprocessing is idempotent |
| Cursor deleted | Full scan from newest within `BACKFILL_DAYS` |

`BACKFILL_DAYS` only applies when a video has no cursor. To re-backfill an
existing video:

```sql
DELETE FROM dbo.cursors WHERE scope = 'video:<video-id>';
```

Deleting a cursor does not delete comments, transcripts, or reply history. The
next poll starts at the newest comment and upserts by ID, so reprocessing is
safe.

If the worker reaches `MAX_PAGES`, the cursor points to the **oldest** processed
comment rather than the newest. The next run reprocesses the overlap and
continues further back; the cursor temporarily acts as a continuation pointer.

The cursor tracks **top-level comment threads**, not every new reply on every
old thread. `commentThreads.list?order=time` is ordered by the top-level
comment time, so a new reply on an old thread may not appear near the top. The
worker stores inline replies returned with each thread, but it does not
independently poll old threads. Catching those later would require a
channel-wide `allThreadsRelatedToChannelId` poll or a separate thread cursor.

### Dry run and backfill

Generate drafts without posting:

```bash
az containerapp job update \
  --name tubectl-prod-worker \
  --resource-group tubectl-prod-rg \
  --args="--dry-run"
```

The equals form is required; otherwise the Azure CLI parses `--dry-run` as its
own option. Remove the override after review:

```bash
az containerapp job update \
  --name tubectl-prod-worker \
  --resource-group tubectl-prod-rg \
  --args=""
```

See [Cursor semantics](#cursor-semantics) above for backfill and `MAX_PAGES`
behavior.

### Manual deployment

Infrastructure stays manual. After a SHA tag is pushed, either:

- Open **Actions → Infrastructure → Run workflow**, check `apply`, and set
  `worker_image` to `ghcr.io/<owner>/tubectl-worker:sha-<full-sha>`, or
- Run it from the CLI:

```bash
gh workflow run infra.yml \
  -f apply=true \
  -f worker_image=ghcr.io/<owner>/tubectl-worker:sha-<full-sha>
```

Or apply locally from `infra/envs/prod`:

```bash
terraform apply -var "worker_image=ghcr.io/<owner>/tubectl-worker:sha-<full-sha>"
```

The job validates the image when it is created, so the tag must already exist
and be publicly pullable. The workflow default is `:latest`; use a
`sha-<full-sha>` tag for reproducible deployments. If the tag does not exist,
the apply fails with `MANIFEST_UNKNOWN`.

To run the job immediately instead of waiting for the schedule:

```bash
az containerapp job start \
  --name "$(terraform output -raw worker_job_name)" \
  --resource-group "$(terraform output -raw resource_group_name)"
```

## 6. GitHub Actions

`.github/workflows/infra.yml` handles the deployment:

| Event | What runs |
|---|---|
| Pull request touching `infra/**` | `terraform fmt -check` and `terraform validate` only |
| Push to `main` touching `infra/**` | Validate, plan, then apply |
| Manual dispatch | Validate and plan; apply only when `apply` is checked |
| `workflow_call` | Available for future automated deployment; not wired yet |

The workflow authenticates with OIDC directly; there is no `azure/login` step
and no stored client secret. The `plan` job uses the `refs/heads/main`
federated credential, while the `apply` job runs in the `prod` GitHub
Environment and uses the `environment:prod` credential.

The Azure identifiers are stored as **repository secrets** (Settings → Secrets
and variables → Actions → Secrets):

| Secret | Source |
|---|---|
| `AZURE_CLIENT_ID` | `terraform output -raw client_id` in `infra/bootstrap` |
| `AZURE_TENANT_ID` | `terraform output -raw tenant_id` |
| `AZURE_SUBSCRIPTION_ID` | `terraform output -raw subscription_id` |

```bash
# From the repository root, after bootstrap has been applied:
gh secret set AZURE_CLIENT_ID       --body "$(terraform -chdir=infra/bootstrap output -raw client_id)"
gh secret set AZURE_TENANT_ID       --body "$(terraform -chdir=infra/bootstrap output -raw tenant_id)"
gh secret set AZURE_SUBSCRIPTION_ID --body "$(terraform -chdir=infra/bootstrap output -raw subscription_id)"
```

They are identifiers, not credentials: OIDC still issues a short-lived token at
runtime, and the federated credential is what authorizes the exchange.

The remaining Terraform inputs are **repository variables** (Settings → Secrets
and variables → Actions → Variables):

| Variable | Source / purpose |
|---|---|
| `TF_STATE_RESOURCE_GROUP` | `terraform output -raw state_resource_group_name` |
| `TF_STATE_STORAGE_ACCOUNT` | `terraform output -raw state_storage_account_name` |
| `TF_APP_RESOURCE_GROUP` | `terraform output -raw app_resource_group_name` |
| `TF_SQL_ADMIN_LOGIN` | Entra admin display name used in `terraform.tfvars` |
| `TF_SQL_ADMIN_OBJECT_ID` | Entra admin object ID used in `terraform.tfvars` |
| `TF_LOCATION` | Optional; defaults to `eastus` |
| `TF_SQL_LOCATION` | Optional; SQL region when `TF_LOCATION` is restricted (for example `centralus`) |
| `TF_SQL_SERVER_NAME` | Optional; explicit globally unique SQL server name when a previous name is stuck |
| `WORKER_IMAGE` | Optional; defaults to `ghcr.io/manuelgilm/tubectl-worker:latest` |
| `TF_NAME_PREFIX` | Optional; defaults to `tubectl` |
| `TF_ENVIRONMENT` | Optional; defaults to `prod` |
| `TF_SQL_DATABASE_NAME` | Optional; defaults to `tubectl` |
| `MLFLOW_SERVER_URL` | Optional; defaults to the sandbox server |
| `MLFLOW_EXPERIMENT_ID` | Optional; currently unused by the worker (trace tooling only) |
| `PROMPT_NAME` | Optional; MLflow prompt reference, defaults to `sama_bot_system_prompt@champion` |

Create a GitHub Environment named `prod` and require reviewers if you want a
manual gate before `terraform apply`. The `environment:prod` federated
credential only works from that environment.

To have an image build deploy automatically later, call this workflow from the
image workflow:

```yaml
jobs:
  deploy:
    permissions:
      contents: read
      id-token: write
    uses: ./.github/workflows/infra.yml
    secrets: inherit
    with:
      worker_image: ghcr.io/manuelgilm/tubectl-worker:sha-${{ github.sha }}
```

Do not add a `pull_request` federated credential: fork PRs share that subject
and would inherit deploy permissions. The workflow intentionally runs validation
only for pull requests, with no Azure credentials.

The hosted worker is the only comment-reply automation. There is no GitHub
Actions reply workflow; the remaining workflows build the worker image, deploy
infrastructure, and publish CLI releases.

## Cost and free-tier behavior

- **Azure SQL free tier** pauses after 15 minutes idle, so each 30-minute run
  pays a short resume cost. It also pauses when the monthly 100k vCore-second
  allowance is exhausted; with `AutoPause`, the database is unavailable until
  the next calendar month. Add an alert on the `Free amount remaining` metric.
- The free tier has no SLA and cannot be enabled on an existing database.
- **Container Apps Job**: 0.25 vCPU and 0.5 GiB for roughly 2–5 minutes per run,
  48 times a day, stays well inside the monthly free grant.
- **Key Vault**: billed per operation; this workload is negligible.

There is intentionally no application storage account in v1. Transcripts are
small text and live in Azure SQL; raw API payloads are not retained. The only
storage account is the Terraform state account created by bootstrap.

## Security notes

- This repository is public. No secret values, state files, or plans belong in
  git. `.gitignore` covers `*.tfstate`, `*.tfplan`, `*.tfvars`, `backend.hcl`,
  `.env*`, `set_env.sh`, and `meta.txt`.
- OIDC federation is scoped to `refs/heads/main` and the `prod` environment.
  Fork pull requests do not receive Azure credentials.
- The workflow pins third-party actions by commit SHA. In the repository
  settings, require approval for outside collaborators and restrict Actions to
  trusted actions; fork PRs run only the validation job.
- Do not add a `pull_request` federated credential without a separate read-only
  identity; fork PRs can otherwise inherit deploy permissions.
- SQL uses Entra-only authentication. The Terraform state account has shared
  key access disabled and the backend uses Entra ID. There is no application
  storage account in v1.
- The SQL firewall allows Azure-internal traffic via the special `0.0.0.0`
  rule. Move to a private endpoint before exposing this beyond a prototype.
- Key Vault has purge protection enabled. Deleting the vault leaves it
  recoverable for the soft-delete window.

## Teardown

`prevent_destroy` is set on the state account, SQL server, database, and Key
Vault. Removing them requires editing those lifecycles or removing them from
state first. For example, from `infra/envs/prod`:

```bash
terraform state rm azapi_resource.database
terraform state rm azurerm_mssql_server.this
terraform state rm azurerm_key_vault.this
```

That removes the resources from Terraform's inventory but leaves them in
Azure; delete them manually in the portal or with the CLI. This is deliberate:
a stray `terraform destroy` should not erase your message history or
credentials.

## Troubleshooting

| Symptom | Likely cause |
|---|---|
| `terraform init` cannot access state | The identity lacks `Storage Blob Data Contributor` on the state account, or `backend.hcl` is wrong |
| SQL apply fails with `ProvisioningDisabled` | Azure SQL is restricted in `location`. Set `sql_location` to an allowed region such as `centralus` or `brazilsouth` |
| SQL apply fails with `InvalidResourceLocation` | A failed server with the same name exists in another region. Set `sql_server_name` to a new globally unique name, or delete the old server |
| OIDC login fails with `AADSTS700213` | The federated credential subject does not match the token claim. Copy the `sub` value from the run log and update the credential; also check whether the repository uses GitHub's immutable subject format |
| Job never runs | Cron has six fields; the provider accepts it silently. Use `*/30 * * * *` |
| Job fails pulling the image | The GHCR package is private or the tag does not exist |
| SQL login fails with `Azure AD only authentication is enabled` | The worker is using the plain `sqlserver` driver, which ignores `fedauth`. Rebuild with the `azuread` connector |
| SQL login fails with `<token-identified principal>` | The database user SID does not match the managed identity. Verify `sys.database_principals` and recreate the user if stale |
| Worker finds no comments | No comments within `BACKFILL_DAYS`, or the cursor already points past them. Increase the window or delete the cursor |
| Key Vault returns `404 SecretNotFound` | Create the missing secret; the worker requires `youtube-client-id`, `youtube-client-secret`, and `youtube-refresh-token` |
| New videos do not appear | `registered_videos.yaml` is baked into the image. Commit the change, rebuild, and deploy |
| `CREATE USER ... FROM EXTERNAL PROVIDER` fails | The connected identity is not the Entra admin for the server |
| Key Vault 403 | Role assignment has not propagated, or the worker uses the wrong `AZURE_CLIENT_ID` |
| Database unavailable at month end | Free vCore allowance exhausted with `AutoPause` behavior |
