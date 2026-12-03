# -----------------------------------------------------------------------------
# Azure SQL: free-tier serverless database
#
# The free-tier flags are not exposed by azurerm_mssql_database yet, so the
# database itself is managed through AzAPI (the documented Microsoft path).
# -----------------------------------------------------------------------------

resource "azurerm_mssql_server" "this" {
  name                = local.sql_server_name
  resource_group_name = data.azurerm_resource_group.this.name
  location            = coalesce(var.sql_location, var.location)
  version             = "12.0"

  minimum_tls_version                  = "1.2"
  public_network_access_enabled        = true
  outbound_network_restriction_enabled = false

  azuread_administrator {
    login_username              = var.sql_admin_login
    object_id                   = var.sql_admin_object_id
    tenant_id                   = data.azurerm_client_config.current.tenant_id
    azuread_authentication_only = true
  }

  tags = local.tags

  lifecycle {
    prevent_destroy = true
  }
}

# The special 0.0.0.0 rule allows Azure-internal traffic (the Container Apps
# job). It does not allow arbitrary internet clients. Replace this with a
# private endpoint when moving beyond the prototype stage.
resource "azurerm_mssql_firewall_rule" "azure_services" {
  name             = "AllowAzureServices"
  server_id        = azurerm_mssql_server.this.id
  start_ip_address = "0.0.0.0"
  end_ip_address   = "0.0.0.0"
}

resource "azapi_resource" "database" {
  type      = "Microsoft.Sql/servers/databases@2025-01-01"
  name      = var.sql_database_name
  parent_id = azurerm_mssql_server.this.id
  location  = azurerm_mssql_server.this.location
  tags      = local.tags

  body = {
    sku = {
      name     = "GP_S_Gen5"
      tier     = "GeneralPurpose"
      family   = "Gen5"
      capacity = 2
    }
    properties = {
      collation                        = "SQL_Latin1_General_CP1_CI_AS"
      maxSizeBytes                     = 34359738368
      useFreeLimit                     = true
      freeLimitExhaustionBehavior      = "AutoPause"
      requestedBackupStorageRedundancy = "Local"
    }
  }

  lifecycle {
    prevent_destroy = true
  }
}
