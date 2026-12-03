output "resource_group_name" {
  value = data.azurerm_resource_group.this.name
}

output "location" {
  value = var.location
}

output "sql_server_fqdn" {
  description = "SQL server hostname used by the worker."
  value       = azurerm_mssql_server.this.fully_qualified_domain_name
}

output "sql_server_name" {
  description = "SQL server resource name (not the FQDN)."
  value       = azurerm_mssql_server.this.name
}

output "sql_database_name" {
  value = var.sql_database_name
}

output "key_vault_name" {
  value = azurerm_key_vault.this.name
}

output "key_vault_uri" {
  value = azurerm_key_vault.this.vault_uri
}

output "worker_job_name" {
  value = azurerm_container_app_job.worker.name
}

output "worker_identity_name" {
  description = "Display name to use in CREATE USER ... FROM EXTERNAL PROVIDER."
  value       = azurerm_user_assigned_identity.worker.name
}

output "worker_identity_client_id" {
  value = azurerm_user_assigned_identity.worker.client_id
}

output "worker_identity_principal_id" {
  value = azurerm_user_assigned_identity.worker.principal_id
}
