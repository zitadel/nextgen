terraform {
  required_version = ">= 1.13.0"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.12"
    }
  }

  # A try-out keeps its state on the machine that runs it (gitignored), so
  # it touches no state of base/. `tofu destroy` ends it.
}

provider "google" {
  project = var.project

  default_labels = {
    managed-by = "opentofu"
    root       = "deploy-cloud-cells-trial"
  }
}
