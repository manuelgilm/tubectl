# Infrastructure

Terraform for the hosted `tubectl` worker. Everything here is designed to fit
inside Azure's free allowances for a single-user deployment.

```text
GitHub Actions ──OIDC──▶ Azure
                          ├── Resource group
                          ├── Azure SQL (free tier, Entra-only auth)
                          │     comments, replies, cursors, job state
                          ├── Blob Storage
                          │     transcripts, raw payloads, prompt snapshots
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
| Azure SQL server + database | Messages and reply state | 100k vCore-s, 32 GB/month |
| Key Vault | Runtime secrets | Pennies per 10k operations |
| Storage account + `artifacts` container | Transcripts and payloads | Pennies per GB |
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
└── envs/prod/          # SQL, Key Vault, Blob, Container Apps Job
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

`sql_location` only affects the SQL server and database. Key Vault, Blob
Storage, and Container Apps stay in `location`.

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
```

The worker reads these by name using its managed identity. If CI applies
Terraform and you apply from your laptop, set `operator_object_id` to your own
object ID so you have `Key Vault Secrets Officer` on the vault.

Refresh tokens can rotate. The worker has write access to the vault so it can
persist a rotated token. If you prefer read-only access, remove the write role
and accept that a rotated token must be updated manually.

## 5. Worker image

Pushing a Go change to `main` runs `.github/workflows/worker-image.yml`:

1. `go test ./...` and `go vet ./...`
2. Builds the root `Dockerfile`
3. Pushes `ghcr.io/<owner>/tubectl-worker:sha-<full-sha>` and `:latest`
4. Smoke-tests the image on pull requests (build only, no push)

The current `tubectl worker` command is a placeholder that prints one line and
exits. It exists to validate the image and the scheduled job before the polling
loop is implemented.

GHCR packages are **private by default**. Set the package visibility to public
once in the GitHub package settings; the Container Apps Job has no registry
credentials and pulls anonymously. Use the SHA tag for deployments; `latest` is
only a convenience alias.

Local build and smoke test:

```bash
docker build -t tubectl-worker:local .
docker run --rm tubectl-worker:local
# tubectl worker: dummy run (polling not implemented yet)
```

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

The `:bootstrap` default lets the first `terraform apply` succeed before an
image exists; executions fail until a real image is configured.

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
| `WORKER_IMAGE` | Optional; defaults to `ghcr.io/manuelgilm/tubectl-worker:bootstrap` |
| `TF_NAME_PREFIX` | Optional; defaults to `tubectl` |
| `TF_ENVIRONMENT` | Optional; defaults to `prod` |
| `TF_SQL_DATABASE_NAME` | Optional; defaults to `tubectl` |
| `MLFLOW_SERVER_URL` | Optional; defaults to the sandbox server |
| `MLFLOW_EXPERIMENT_ID` | Optional; defaults to `0` |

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

## Cost and free-tier behavior

- **Azure SQL free tier** pauses after 15 minutes idle, so each 30-minute run
  pays a short resume cost. It also pauses when the monthly 100k vCore-second
  allowance is exhausted; with `AutoPause`, the database is unavailable until
  the next calendar month. Add an alert on the `Free amount remaining` metric.
- The free tier has no SLA and cannot be enabled on an existing database.
- **Container Apps Job**: 0.25 vCPU and 0.5 GiB for roughly 2–5 minutes per run,
  48 times a day, stays well inside the monthly free grant.
- **Blob**: a few megabytes per video. The `raw/` prefix expires after 90 days.
- **Key Vault**: billed per operation; this workload is negligible.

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
  key access disabled. The artifacts account has shared key access enabled
  because the `azurerm` provider waits for the Blob service with the account key
  during creation; the worker still authenticates with its managed identity and
  never uses that key. Replace the account with an AzAPI-managed resource if you
  need keys disabled.
- The SQL firewall allows Azure-internal traffic via the special `0.0.0.0`
  rule. Move to a private endpoint before exposing this beyond a prototype.
- Key Vault has purge protection enabled. Deleting the vault leaves it
  recoverable for the soft-delete window.

## Teardown

`prevent_destroy` is set on the state account, SQL server, database, Key Vault,
and storage account. Removing them requires editing those lifecycles or
removing them from state first. For example, from `infra/envs/prod`:

```bash
terraform state rm azapi_resource.database
terraform state rm azurerm_mssql_server.this
terraform state rm azurerm_key_vault.this
terraform state rm azurerm_storage_account.artifacts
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
| Storage apply fails with `KeyBasedAuthenticationNotPermitted` | `shared_access_key_enabled = false` makes the provider's create-time Blob wait fail. Enable shared key access (the worker still uses Entra) or create the account with AzAPI |
| Storage account is tainted after a failed apply | `terraform untaint azurerm_storage_account.artifacts` after enabling shared key access, or remove the empty account and re-apply |
| OIDC login fails with `AADSTS700213` | The federated credential subject does not match the token claim. Copy the `sub` value from the run log and update the credential; also check whether the repository uses GitHub's immutable subject format |
| Job never runs | Cron has six fields; the provider accepts it silently. Use `*/30 * * * *` |
| Job fails pulling the image | The GHCR package is private or the tag does not exist |
| SQL login fails for the worker | `CREATE USER` was not run, or the identity has no database role |
| `CREATE USER ... FROM EXTERNAL PROVIDER` fails | The connected identity is not the Entra admin for the server |
| Key Vault 403 | Role assignment has not propagated, or the worker uses the wrong `AZURE_CLIENT_ID` |
| Database unavailable at month end | Free vCore allowance exhausted with `AutoPause` behavior |

### Plan fails reading the application resource group

An `AuthorizationFailed` for `Microsoft.Resources/subscriptions/resourceGroups/read`
means the deploy identity cannot read the configured application resource group.
Successful backend initialization only confirms access to the state account;
it does not confirm access to the application resource group.

From `infra/bootstrap`, using the **original bootstrap state** and an Azure
login with permission to inspect the subscription and role assignments:

```bash
az account set --subscription "$(terraform output -raw subscription_id)"
APP_RG=$(terraform output -raw app_resource_group_name)
CLIENT_ID=$(terraform output -raw client_id)
PRINCIPAL_ID=$(az ad sp show --id "$CLIENT_ID" --query id -o tsv)
SCOPE=$(az group show --name "$APP_RG" --query id -o tsv)
az role assignment list --assignee-object-id "$PRINCIPAL_ID" \
  --scope "$SCOPE" --include-inherited --all -o table
```

Check that the subscription and tenant match the `AZURE_SUBSCRIPTION_ID` and
`AZURE_TENANT_ID` repository secrets, `CLIENT_ID` matches `AZURE_CLIENT_ID`,
and `APP_RG` matches the `TF_APP_RESOURCE_GROUP` repository variable. Compare
`PRINCIPAL_ID` with the object ID in the error. The bootstrap configuration
grants this principal `Contributor` and `User Access Administrator` on the
application group; an inherited role can also grant access. If the group is
missing, `az group show` fails and the group must be restored or the
configuration corrected.

If bootstrap-managed resources or assignments are missing, review
`terraform plan` in `infra/bootstrap` with its original state and apply the
appropriate changes with an authorized operator. Do not initialize a fresh
bootstrap state to repair existing resources. Allow time for role assignments
to propagate, then run the Infrastructure workflow again.
