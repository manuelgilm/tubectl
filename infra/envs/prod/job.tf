# -----------------------------------------------------------------------------
# Scheduled worker
#
# A Container Apps Job runs the Go worker to completion every 30 minutes. The
# job is idempotent: a retry is safe because reply state is guarded by a unique
# comment_id in SQL and a single-flight lease.
# -----------------------------------------------------------------------------

resource "azurerm_log_analytics_workspace" "this" {
  name                = "${local.name_prefix}-law"
  location            = var.location
  resource_group_name = data.azurerm_resource_group.this.name
  sku                 = "PerGB2018"
  retention_in_days   = 30

  tags = local.tags
}

resource "azurerm_container_app_environment" "this" {
  name                       = "${local.name_prefix}-cae"
  location                   = var.location
  resource_group_name        = data.azurerm_resource_group.this.name
  log_analytics_workspace_id = azurerm_log_analytics_workspace.this.id

  tags = local.tags
}

resource "azurerm_container_app_job" "worker" {
  name                         = "${local.name_prefix}-worker"
  location                     = var.location
  resource_group_name          = data.azurerm_resource_group.this.name
  container_app_environment_id = azurerm_container_app_environment.this.id

  # The schedule fires every 30 minutes. A run may not exceed 29 minutes, so a
  # slow invocation cannot overlap the next trigger indefinitely.
  replica_timeout_in_seconds = 1740
  replica_retry_limit        = 1

  schedule_trigger_config {
    cron_expression          = var.worker_schedule
    parallelism              = 1
    replica_completion_count = 1
  }

  template {
    container {
      name   = "worker"
      image  = var.worker_image
      cpu    = 0.25
      memory = "0.5Gi"

      env {
        name  = "AZURE_CLIENT_ID"
        value = azurerm_user_assigned_identity.worker.client_id
      }
      env {
        name  = "AZURE_TENANT_ID"
        value = data.azurerm_client_config.current.tenant_id
      }
      env {
        name  = "KEY_VAULT_URI"
        value = azurerm_key_vault.this.vault_uri
      }
      env {
        name  = "SQL_SERVER"
        value = azurerm_mssql_server.this.fully_qualified_domain_name
      }
      env {
        name  = "SQL_DATABASE"
        value = var.sql_database_name
      }
      env {
        name  = "SQL_FEDAUTH"
        value = "ActiveDirectoryManagedIdentity"
      }
      env {
        name  = "WORKER_MODEL"
        value = "gpt-4o-mini"
      }
      env {
        name  = "PROMPT_NAME"
        value = var.prompt_name
      }
      env {
        name  = "BACKFILL_DAYS"
        value = "7"
      }
      env {
        name  = "MAX_PAGES"
        value = "5"
      }
      env {
        name  = "MAX_REPLIES_PER_RUN"
        value = "25"
      }
      env {
        name  = "MAX_REPLIES_PER_DAY"
        value = "50"
      }
      env {
        name  = "REGISTERED_VIDEOS_FILE"
        value = "/registered_videos.yaml"
      }
      env {
        name  = "TRANSCRIPT_LANGUAGE"
        value = "en"
      }
      env {
        name  = "MLFLOW_SERVER_URL"
        value = var.mlflow_server_url
      }
      env {
        name  = "MLFLOW_EXPERIMENT_ID"
        value = var.mlflow_experiment_id
      }
    }
  }

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.worker.id]
  }

  tags = local.tags
}
