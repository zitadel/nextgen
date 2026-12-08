variable "environment" {
  type = string
}

variable "team" {
  type    = string
  default = "platform"
}

variable "cluster_ids" {
  description = "Every Aurora cluster of the environment."
  type        = list(string)
}

variable "cp_copy_cluster_ids" {
  description = "The cp's read-only copies (secondaries) that cells read."
  type        = list(string)
}

variable "max_connections" {
  description = "max_connections of the instance class (db.r8g.large: about 1,700 on Aurora PostgreSQL)."
  type        = number
  default     = 1700
}

variable "notify" {
  description = "Who a monitor notifies, e.g. the incident.io integration handle."
  type        = string
}
