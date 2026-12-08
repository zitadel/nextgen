variable "name" {
  description = "e.g. nextgen-preview-euc1-logs; names the stream, roles and failed-data bucket."
  type        = string
}

variable "log_group_names" {
  description = "CloudWatch Logs groups in this region to ship. They must exist (create them in OpenTofu first)."
  type        = list(string)
}

variable "permissions_boundary" {
  description = "Policy ARN set as permissions boundary on the module's roles (the management account requires one)."
  type        = string
  default     = null
}

variable "datadog_logs_url" {
  description = "Datadog's Firehose log intake for our site (EU)."
  type        = string
  default     = "https://aws-kinesis-http-intake.logs.datadoghq.eu/v1/input"
}

variable "datadog_tags" {
  description = "Common attributes Datadog adds to every log of this stream, e.g. env."
  type        = map(string)
  default     = {}
}

variable "tags" {
  type    = map(string)
  default = {}
}
