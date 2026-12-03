variable "name_prefix" {
  description = "Short lowercase prefix used in resource names."
  type        = string
  default     = "tubectl"

  validation {
    condition     = can(regex("^[a-z][a-z0-9]{2,9}$", var.name_prefix))
    error_message = "name_prefix must be 3-10 lowercase alphanumeric characters starting with a letter."
  }
}

variable "environment" {
  description = "Environment name used in the application resource group."
  type        = string
  default     = "prod"

  validation {
    condition     = can(regex("^[a-z][a-z0-9]{1,9}$", var.environment))
    error_message = "environment must be 2-10 lowercase alphanumeric characters starting with a letter."
  }
}

variable "location" {
  description = "Azure region. East US is typically among the cheapest regions with full service availability."
  type        = string
  default     = "eastus"
}

variable "github_repository" {
  description = "GitHub repository allowed to federate into Azure, as owner/repo."
  type        = string
  default     = "manuelgilm/tubectl"

  validation {
    condition     = can(regex("^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$", var.github_repository))
    error_message = "github_repository must be in owner/repo form."
  }
}
