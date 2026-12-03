data "azurerm_client_config" "current" {}

data "azurerm_resource_group" "this" {
  name = var.resource_group_name
}

resource "random_string" "suffix" {
  length  = 6
  special = false
  upper   = false
}

locals {
  name_prefix = "${var.name_prefix}-${var.environment}"

  # Globally unique names. Key Vault has tight length and character rules, so
  # it uses the short prefix without the environment.
  key_vault_name  = "${var.name_prefix}-kv-${random_string.suffix.result}"
  sql_server_name = var.sql_server_name != "" ? var.sql_server_name : "${local.name_prefix}-sql-${random_string.suffix.result}"

  tags = {
    project     = "tubectl"
    environment = var.environment
    managed_by  = "terraform"
  }
}
