# -----------------------------------------------------------------------------
# Key Vault
#
# Terraform provisions the vault and its permissions, but never the secret
# values. Values are set once with:
#
#   az keyvault secret set --vault-name <name> --name <secret> --value ...
#
# Keeping values out of Terraform keeps them out of the state file, which is
# important for a public repository.
# -----------------------------------------------------------------------------

resource "azurerm_key_vault" "this" {
  name                          = local.key_vault_name
  location                      = var.location
  resource_group_name           = data.azurerm_resource_group.this.name
  tenant_id                     = data.azurerm_client_config.current.tenant_id
  sku_name                      = "standard"
  rbac_authorization_enabled    = true
  purge_protection_enabled      = true
  soft_delete_retention_days    = 7
  public_network_access_enabled = true

  tags = local.tags

  lifecycle {
    prevent_destroy = true
  }
}

# The identity running the deployment (GitHub OIDC or a local operator) needs
# to be able to write the secret values.
resource "azurerm_role_assignment" "deployer_secrets_officer" {
  scope                = azurerm_key_vault.this.id
  role_definition_name = "Key Vault Secrets Officer"
  principal_id         = data.azurerm_client_config.current.object_id
}

# The worker reads all secrets and writes back rotated refresh tokens, so it
# needs Secrets Officer rather than the read-only Secrets User role.
resource "azurerm_role_assignment" "worker_secrets_officer" {
  scope                = azurerm_key_vault.this.id
  role_definition_name = "Key Vault Secrets Officer"
  principal_id         = azurerm_user_assigned_identity.worker.principal_id
}

# Optional human operator, useful when CI is the only identity that applies
# Terraform. Set operator_object_id in terraform.tfvars to your own object ID.
resource "azurerm_role_assignment" "operator_secrets_officer" {
  count = var.operator_object_id == null ? 0 : 1

  scope                = azurerm_key_vault.this.id
  role_definition_name = "Key Vault Secrets Officer"
  principal_id         = var.operator_object_id
}
