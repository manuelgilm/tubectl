variable "resource_group_name" {
  description = "Application resource group created by the bootstrap stack."
  type        = string
}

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
  description = "Environment name."
  type        = string
  default     = "prod"

  validation {
    condition     = can(regex("^[a-z][a-z0-9]{1,9}$", var.environment))
    error_message = "environment must be 2-10 lowercase alphanumeric characters starting with a letter."
  }
}

variable "location" {
  description = "Azure region for all resources except SQL. East US is typically among the cheapest regions."
  type        = string
  default     = "eastus"
}

variable "sql_admin_login" {
  description = "Display name of the Microsoft Entra admin for the SQL server (a user or group)."
  type        = string
}

variable "sql_admin_object_id" {
  description = "Object ID of the Microsoft Entra admin user or group for the SQL server."
  type        = string

  validation {
    condition     = can(regex("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$", var.sql_admin_object_id))
    error_message = "sql_admin_object_id must be an Entra object ID (UUID)."
  }
}

variable "sql_location" {
  description = "Region for the SQL server. Falls back to var.location when empty. Azure SQL provisioning is restricted in some regions."
  type        = string
  default     = ""
}

variable "sql_server_name" {
  description = "Optional explicit SQL server name. Must be globally unique. Defaults to <name_prefix>-sql-<suffix>. Use this when a previous failed server name is stuck in another region."
  type        = string
  default     = ""

  validation {
    condition     = var.sql_server_name == "" || can(regex("^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$", var.sql_server_name))
    error_message = "sql_server_name must be 3-63 lowercase letters, numbers, or hyphens, and must start and end with a letter or number."
  }
}

variable "sql_database_name" {
  description = "Database name."
  type        = string
  default     = "tubectl"
}

variable "worker_image" {
  description = "Container image for the scheduled worker, preferably pinned by commit SHA."
  type        = string

  validation {
    condition     = length(trimspace(var.worker_image)) > 0
    error_message = "worker_image must not be empty."
  }
}

variable "worker_schedule" {
  description = "Five-field cron expression in UTC. The provider does not validate this, and a six-field expression silently never runs."
  type        = string
  default     = "*/30 * * * *"

  validation {
    condition     = length(split(" ", trimspace(var.worker_schedule))) == 5
    error_message = "worker_schedule must be a five-field cron expression, for example \"*/30 * * * *\"."
  }
}

variable "mlflow_server_url" {
  description = "MLflow tracking server used for prompts and traces."
  type        = string
  default     = "https://sandbox-mlflow.gilmanuel.com"
}

variable "mlflow_experiment_id" {
  description = "MLflow experiment that receives traces."
  type        = string
  default     = "0"
}

variable "prompt_name" {
  description = "MLflow prompt reference for the worker, optionally as name@alias. If the MLflow server is unavailable, the worker falls back to its built-in prompt."
  type        = string
  default     = "sama_bot_system_prompt@champion"
}

variable "operator_object_id" {
  description = "Optional Entra object ID of a human operator who should be able to read and write Key Vault secrets."
  type        = string
  default     = null

  validation {
    condition     = var.operator_object_id == null || can(regex("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$", var.operator_object_id))
    error_message = "operator_object_id must be an Entra object ID (UUID) or null."
  }
}
