# zitadel-cloud-infra: what the removal itself needs (README.md).

resource "google_project_service" "infra" {
  for_each = toset([
    "artifactregistry.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "serviceusage.googleapis.com",
    # The GitHub identities live here, so Google bills their Cloud SQL
    # Admin calls to this project.
    "sqladmin.googleapis.com",
    "storage.googleapis.com",
    "sts.googleapis.com",
  ])

  project            = local.infra.id
  service            = each.value
  disable_on_destroy = false
}

# OpenTofu state. Made by hand before the first `tofu init`, then imported.
resource "google_storage_bucket" "tfstate" {
  project                     = local.infra.id
  name                        = "zitadel-cloud-tfstate"
  location                    = upper(local.region)
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  force_destroy               = false

  versioning {
    enabled = true
  }

  # Keep the 30 newest old versions of every state file.
  lifecycle_rule {
    action {
      type = "Delete"
    }
    condition {
      num_newer_versions = 30
      with_state         = "ARCHIVED"
    }
  }

  lifecycle {
    prevent_destroy = true
  }
}
