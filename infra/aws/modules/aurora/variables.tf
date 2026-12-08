variable "name" {
  description = "Cluster identifier, e.g. nextgen-preview-cp-euc1."
  type        = string
}

variable "role" {
  description = "primary (writer of a global database), secondary (read-only copy of one) or regional (no global database)."
  type        = string
  validation {
    condition     = contains(["primary", "secondary", "regional"], var.role)
    error_message = "role must be primary, secondary or regional."
  }
}

variable "global_cluster_id" {
  description = "The global database this cluster belongs to; null for a regional cluster."
  type        = string
  default     = null
}

variable "engine_version" {
  description = "Aurora PostgreSQL version, the same on every cluster of a global database."
  type        = string
}

variable "instance_class" {
  type    = string
  default = "db.r8g.large"
}

variable "instance_count" {
  description = "1 = writer only; 2+ adds readers in other AZs that Aurora fails over to."
  type        = number
  default     = 1
}

variable "master_password" {
  description = "Master password for a primary or regional cluster. Comes from the root's random_password; never from tfvars."
  type        = string
  default     = null
  sensitive   = true
}

variable "vpc_id" {
  type = string
}

variable "subnet_ids" {
  description = "Subnets in at least two AZs."
  type        = list(string)
}

variable "allowed_cidrs" {
  description = "CIDRs allowed to reach Postgres on 5432."
  type        = list(string)
}

variable "publicly_accessible" {
  description = "True while Vercel reaches the cluster over the internet (Static IPs); false once PrivateLink is in place."
  type        = bool
  default     = true
}

variable "cron_database" {
  description = "Database pg_cron runs jobs in (cron.database_name). Set on the control plane's clusters."
  type        = string
  default     = null
}

variable "backup_retention_days" {
  type    = number
  default = 14
}

variable "enhanced_monitoring_role_arn" {
  type    = string
  default = null
}

variable "tags" {
  type    = map(string)
  default = {}
}

variable "log_retention_days" {
  description = "How long CloudWatch keeps the Postgres log; Datadog holds the searchable copy."
  type        = number
  default     = 30
}
