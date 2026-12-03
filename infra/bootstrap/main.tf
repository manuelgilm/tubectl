data "azurerm_client_config" "current" {}

resource "random_string" "suffix" {
  length  = 6
  special = false
  upper   = false
}

locals {
  state_resource_group_name = "${var.name_prefix}-tfstate-rg"
  app_resource_group_name   = "${var.name_prefix}-${var.environment}-rg"
  state_storage_name        = "${var.name_prefix}tfstate${random_string.suffix.result}"
}

# Fresh subscriptions may not have these registered yet. Registration is
# idempotent and only needs to happen once per subscription.
resource "azurerm_resource_provider_registration" "required" {
  for_each = toset([
    "Microsoft.App",
    "Microsoft.KeyVault",
    "Microsoft.ManagedIdentity",
    "Microsoft.OperationalInsights",
    "Microsoft.Sql",
    "Microsoft.Storage",
  ])

  name = each.value
}

# -----------------------------------------------------------------------------
# Terraform state
# -----------------------------------------------------------------------------

resource "azurerm_resource_group" "state" {
  name     = local.state_resource_group_name
  location = var.location

  lifecycle {
    prevent_destroy = true
  }
}

resource "azurerm_storage_account" "state" {
  name                            = local.state_storage_name
  resource_group_name             = azurerm_resource_group.state.name
  location                        = azurerm_resource_group.state.location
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

    container_delete_retention_policy {
      days = 30
    }
  }

  lifecycle {
    prevent_destroy = true
  }

  depends_on = [azurerm_resource_provider_registration.required]
}

# Created through the ARM control plane so the state account can keep shared
# key access disabled.
resource "azapi_resource" "state_container" {
  type      = "Microsoft.Storage/storageAccounts/blobServices/containers@2023-05-01"
  name      = "tfstate"
  parent_id = "${azurerm_storage_account.state.id}/blobServices/default"

  body = {
    properties = {
      publicAccess = "None"
    }
  }

  lifecycle {
    prevent_destroy = true
  }
}

# -----------------------------------------------------------------------------
# Application resource group
# -----------------------------------------------------------------------------

resource "azurerm_resource_group" "app" {
  name     = local.app_resource_group_name
  location = var.location

  lifecycle {
    prevent_destroy = true
  }
}

# -----------------------------------------------------------------------------
# GitHub Actions identity (OIDC, no client secret)
# -----------------------------------------------------------------------------

resource "azuread_application" "github" {
  display_name = "${var.name_prefix}-github-deploy"
}

resource "azuread_service_principal" "github" {
  client_id = azuread_application.github.client_id
}

# Deploys from main (pushes and manual workflow_dispatch on main).
resource "azuread_application_federated_identity_credential" "main" {
  application_id = azuread_application.github.id
  display_name   = "github-main"
  description    = "GitHub Actions on the main branch"
  audiences      = ["api://AzureADTokenExchange"]
  issuer         = "https://token.actions.githubusercontent.com"
  subject        = "repo:${var.github_repository}:ref:refs/heads/main"
}

# Deploys that target the protected "prod" GitHub Environment.
resource "azuread_application_federated_identity_credential" "prod_environment" {
  application_id = azuread_application.github.id
  display_name   = "github-prod-environment"
  description    = "GitHub Actions in the protected prod environment"
  audiences      = ["api://AzureADTokenExchange"]
  issuer         = "https://token.actions.githubusercontent.com"
  subject        = "repo:${var.github_repository}:environment:prod"
}

# -----------------------------------------------------------------------------
# Permissions
#
# Scoped to the application resource group rather than the subscription.
# User Access Administrator is required to create the Key Vault and Blob role
# assignments that the worker identity needs.
# -----------------------------------------------------------------------------

resource "azurerm_role_assignment" "sp_contributor" {
  scope                = azurerm_resource_group.app.id
  role_definition_name = "Contributor"
  principal_id         = azuread_service_principal.github.object_id
}

resource "azurerm_role_assignment" "sp_user_access_admin" {
  scope                = azurerm_resource_group.app.id
  role_definition_name = "User Access Administrator"
  principal_id         = azuread_service_principal.github.object_id
}

# The state account uses Entra auth, so both the deploy identity and the
# operator running Terraform locally need data-plane access to the container.
resource "azurerm_role_assignment" "sp_state_blob" {
  scope                = azurerm_storage_account.state.id
  role_definition_name = "Storage Blob Data Contributor"
  principal_id         = azuread_service_principal.github.object_id
}

resource "azurerm_role_assignment" "operator_state_blob" {
  scope                = azurerm_storage_account.state.id
  role_definition_name = "Storage Blob Data Contributor"
  principal_id         = data.azurerm_client_config.current.object_id
}
