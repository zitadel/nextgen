# Staging and production are one definition, applied to each on its own.
# This file holds all that differs between them.

variable "env" {
  description = "staging or production. Set the environment variable TF_VAR_env."
  type        = string
}

locals {
  environments = {
    staging = {
      project_number = "937911952827"
      domain         = "staging.zitadel.io"
      # A project's default hostname is one label under this domain
      # (README.md, "Projects' hostnames").
      projects_domain = "projects.staging.zitadel.io"
      # How far back a point-in-time recovery reaches, in days, and how many
      # daily backups stay. The backups must outlast the recovery's logs.
      recovery_days = 7
      backups       = 14
    }
    # Production serves preview.zitadel.com, the address the docs, the skills
    # and the SDK READMEs already point at.
    production = {
      project_number  = "395620579970"
      domain          = "preview.zitadel.com"
      projects_domain = null # not chosen yet
      recovery_days   = 14
      backups         = 30
    }
  }

  env     = local.environments[var.env]
  project = "zitadel-cloud-${var.env}"
  infra   = "zitadel-cloud-infra"
  region  = "europe-west3" # Frankfurt
}
