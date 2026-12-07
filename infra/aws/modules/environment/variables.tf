variable "environment" {
  description = "preview or prod."
  type        = string
}

variable "engine_version" {
  type    = string
  default = "18.6"
}

variable "instance_class" {
  type    = string
  default = "db.r8g.large"
}

variable "cp_instance_count" {
  description = "Instances in the cp's writer cluster; 2 adds a reader in another AZ to fail over to."
  type        = number
  default     = 1
}

variable "cell_instance_count" {
  type    = number
  default = 1
}

variable "cp_database" {
  description = "The cp's database name, where pg_cron schedules the heartbeat."
  type        = string
}

variable "allowed_cidrs" {
  description = "Vercel's static egress IPs (fra1, iad1) as /32s. Never 0.0.0.0/0."
  type        = list(string)
  validation {
    condition     = !contains(var.allowed_cidrs, "0.0.0.0/0")
    error_message = "Postgres must not be open to the whole internet."
  }
}

variable "tags" {
  type    = map(string)
  default = {}
}

variable "datadog_api_key" {
  description = "For the log forwarders; read only when a stream is created."
  type        = string
  sensitive   = true
  default     = ""
}
