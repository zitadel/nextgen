# zitadel-cloud-infra: shared basics. Runs nothing.

resource "google_project_service" "infra" {
  for_each = toset([
    "artifactregistry.googleapis.com",
    # Calls from the GitHub identities may be billed here (see sqladmin).
    "certificatemanager.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "serviceusage.googleapis.com",
    # The GitHub identities live here, so Google bills their Cloud SQL
    # Admin calls to this project, even for the preview instance.
    "sqladmin.googleapis.com",
    "storage.googleapis.com",
    "sts.googleapis.com",
  ])

  project            = local.infra.id
  service            = each.value
  disable_on_destroy = false
}

# OpenTofu state. Made by hand before the first `tofu init`, then imported.
import {
  to = google_storage_bucket.tfstate
  id = "zitadel-cloud-infra/zitadel-cloud-tfstate"
}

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

# One private registry for every cloud image, PR and main builds alike.
# The public release image stays ghcr.io/zitadel/nextgen.
resource "google_artifact_registry_repository" "cloud" {
  project       = local.infra.id
  location      = local.region
  repository_id = "cloud"
  format        = "DOCKER"
  description   = "Internal ZITADEL Cloud images. Not for self-hosting: use ghcr.io/zitadel/nextgen."

  docker_config {
    # Tags carry the commit (pr-123-<sha>, main-<sha>), so none is reused.
    immutable_tags = true
  }

  cleanup_policy_dry_run = false

  cleanup_policies {
    id     = "delete-untagged"
    action = "DELETE"
    condition {
      tag_state  = "UNTAGGED"
      older_than = "604800s" # 7 days
    }
  }

  cleanup_policies {
    id     = "delete-pr"
    action = "DELETE"
    condition {
      tag_state    = "TAGGED"
      tag_prefixes = ["pr-"]
      older_than   = "1209600s" # 14 days
    }
  }

  cleanup_policies {
    id     = "delete-old-main"
    action = "DELETE"
    condition {
      tag_state    = "TAGGED"
      tag_prefixes = ["main-"]
      older_than   = "2592000s" # 30 days
    }
  }

  # Whatever the rules above say, the 20 newest images of each name stay,
  # so a rollback target never disappears.
  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions {
      keep_count = 20
    }
  }

  depends_on = [google_project_service.infra]
}
