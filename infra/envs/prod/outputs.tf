output "resource_group_name" {
  value = data.azurerm_resource_group.this.name
}

output "location" {
  value = var.location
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
  description = "Display name of the worker's user-assigned identity."
  value       = azurerm_user_assigned_identity.worker.name
}

output "worker_identity_client_id" {
  value = azurerm_user_assigned_identity.worker.client_id
}

output "worker_identity_principal_id" {
  value = azurerm_user_assigned_identity.worker.principal_id
}
