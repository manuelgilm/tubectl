# User-assigned identity for the scheduled worker. User-assigned (rather than
# system-assigned) keeps the principal stable if the job is ever recreated, so
# the database user and role assignments survive.
resource "azurerm_user_assigned_identity" "worker" {
  name                = "${local.name_prefix}-worker-id"
  resource_group_name = data.azurerm_resource_group.this.name
  location            = var.location
  tags                = local.tags
}
