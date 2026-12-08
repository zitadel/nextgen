variable "environment" {
  type = string
}

variable "cp_cluster_ids" {
  description = "Every regional cluster of the cp's global database."
  type        = list(string)
}

variable "cell_cluster_ids" {
  description = "Cell name to its cluster id."
  type        = object({ eu1 = string, us1 = string })
}

variable "service" {
  description = "The APM service that depends on the datastores."
  type        = string
  default     = "zitadel.server"
}

variable "stage" {
  description = "Catalog lifecycle: development for preview, production for prod."
  type        = string
  default     = "production"
}

variable "tier" {
  type    = string
  default = "1"
}

variable "app_host" {
  description = "Datadog web app host of our site, for the links."
  type        = string
  default     = "app.datadoghq.eu"
}
