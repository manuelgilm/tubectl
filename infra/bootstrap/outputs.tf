output "state_resource_group_name" {
  description = "Resource group holding the Terraform state account."
  value       = azurerm_resource_group.state.name
}

output "state_storage_account_name" {
  description = "Storage account used by the azurerm backend."
  value       = azurerm_storage_account.state.name
}

output "state_container_name" {
  description = "Blob container used by the azurerm backend."
  value       = azapi_resource.state_container.name
}

output "app_resource_group_name" {
  description = "Resource group where the application resources live."
  value       = azurerm_resource_group.app.name
}

output "location" {
  description = "Region used for all resources."
  value       = var.location
}

output "client_id" {
  description = "Client ID of the GitHub Actions deploy identity."
  value       = azuread_application.github.client_id
}

output "tenant_id" {
  description = "Azure tenant ID."
  value       = data.azurerm_client_config.current.tenant_id
}

output "subscription_id" {
  description = "Azure subscription ID."
  value       = data.azurerm_client_config.current.subscription_id
}
