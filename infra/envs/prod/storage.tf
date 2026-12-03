# -----------------------------------------------------------------------------
# Blob Storage: transcripts, raw API payloads, prompt snapshots, exports.
#
# This is artifact storage, not application state. Comments, replies, cursors
# and job state belong in Azure SQL.
# -----------------------------------------------------------------------------

resource "azurerm_storage_account" "artifacts" {
  name                            = local.storage_account_name
  resource_group_name             = data.azurerm_resource_group.this.name
  location                        = var.location
  account_tier                    = "Standard"
  account_replication_type        = "LRS"
  min_tls_version                 = "TLS1_2"
  allow_nested_items_to_be_public = false
  shared_access_key_enabled       = false
  public_network_access_enabled   = true

  blob_properties {
    versioning_enabled = true

    delete_retention_policy {
      days = 30
    }
  }

  tags = local.tags

  lifecycle {
    prevent_destroy = true
  }
}

# ARM control plane, so it works with shared key access disabled.
resource "azapi_resource" "artifacts_container" {
  type      = "Microsoft.Storage/storageAccounts/blobServices/containers@2023-05-01"
  name      = "artifacts"
  parent_id = "${azurerm_storage_account.artifacts.id}/blobServices/default"

  body = {
    properties = {
      publicAccess = "None"
    }
  }
}

resource "azurerm_role_assignment" "worker_blob_contributor" {
  scope                = azurerm_storage_account.artifacts.id
  role_definition_name = "Storage Blob Data Contributor"
  principal_id         = azurerm_user_assigned_identity.worker.principal_id
}

# Lets a local operator inspect blobs with `az storage blob ... --auth-mode login`.
resource "azurerm_role_assignment" "deployer_blob_contributor" {
  scope                = azurerm_storage_account.artifacts.id
  role_definition_name = "Storage Blob Data Contributor"
  principal_id         = data.azurerm_client_config.current.object_id
}

# Raw HTTP payloads are useful for a short audit window, then expensive to
# keep. Transcripts and prompt snapshots are not matched by this rule.
resource "azurerm_storage_management_policy" "artifacts" {
  storage_account_id = azurerm_storage_account.artifacts.id

  rule {
    name    = "expire-raw-payloads"
    enabled = true

    filters {
      prefix_match = ["raw/"]
      blob_types   = ["blockBlob"]
    }

    actions {
      base_blob {
        delete_after_days_since_modification_greater_than = 90
      }
    }
  }
}
