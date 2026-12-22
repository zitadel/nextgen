variable "project" {
  description = "The project the try-out runs in: the preview project, never staging's or production's."
  type        = string
  default     = "zitadel-cloud-preview"

  validation {
    condition     = !contains(["zitadel-cloud-staging", "zitadel-cloud-production"], var.project)
    error_message = "The cells try-out never runs in staging or production."
  }
}

variable "domain" {
  description = "A name whose A record points at the try-out's address, for a Google-managed certificate. Empty, the load balancer answers plain HTTP on its address only."
  type        = string
  default     = ""
}
