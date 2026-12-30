terraform {
  required_version = ">= 1.13.0"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.12"
    }
  }

  # One state per environment, in the bucket that deploy/cloud/base makes.
  # After a change of TF_VAR_env, OpenTofu refuses to plan until
  # `tofu init -reconfigure` has switched to the other state.
  backend "gcs" {
    bucket = "zitadel-cloud-tfstate"
    prefix = var.env
  }
}

provider "google" {
  region = local.region

  default_labels = {
    managed-by = "opentofu"
    root       = "deploy-cloud-environment"
  }
}
