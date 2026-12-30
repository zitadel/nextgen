terraform {
  required_version = ">= 1.13.0"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.12"
    }
  }

  # The bucket is managed in infra.tf. It was made once by hand before the
  # first init and then imported, because a backend cannot create itself.
  backend "gcs" {
    bucket = "zitadel-cloud-tfstate"
    prefix = "base"
  }
}

provider "google" {
  region = local.region

  default_labels = {
    managed-by = "opentofu"
    root       = "deploy-cloud-base"
  }
}
