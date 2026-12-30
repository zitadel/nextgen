# What staging and production run, and nothing else: images built on main
# (deploy/cloud/release/README.md).
#
# Only gh-staging-deploy writes here, and it is federated for
# cloud-staging.yml on main alone (github.tf). Each build tags its images
# main-<commit>, which a release file resolves to: one build per commit.
# Pull request builds go to the `cloud` repository (infra.tf), which
# preview's deployer writes from any branch, so staging and production can
# run only what a main build produced. Tags never move.
#
# Production's deployer reads images here and adds tags (prod-<commit>,
# below), and writes nothing else: the reader role plus a custom role with
# artifactregistry.tags.create on this repository, for the identity
# federated for the `production` environment only.

resource "google_artifact_registry_repository" "release" {
  project       = local.infra.id
  location      = local.region
  repository_id = "release"
  format        = "DOCKER"
  description   = "ZITADEL Cloud images built on main: the only ones staging and production run. Not for self-hosting: use ghcr.io/zitadel/nextgen."

  docker_config {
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
    id     = "delete-old-main"
    action = "DELETE"
    condition {
      tag_state    = "TAGGED"
      tag_prefixes = ["main-"]
      older_than   = "7776000s" # 90 days
    }
  }

  # A KEEP rule wins over every DELETE rule. Production's deploy tags what it
  # rolls prod-<commit>, so a pinned release and its rollback target stay
  # however old they get.
  cleanup_policies {
    id     = "keep-production"
    action = "KEEP"
    condition {
      tag_state    = "TAGGED"
      tag_prefixes = ["prod-"]
    }
  }

  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions {
      keep_count = 20
    }
  }

  depends_on = [google_project_service.infra]
}

resource "google_artifact_registry_repository_iam_member" "release_writer" {
  project    = local.infra.id
  location   = local.region
  repository = google_artifact_registry_repository.release.repository_id
  role       = "roles/artifactregistry.writer"
  member     = google_service_account.gh_staging_deploy.member
}

resource "google_artifact_registry_repository_iam_member" "release_reader_staging_run_agent" {
  project    = local.infra.id
  location   = local.region
  repository = google_artifact_registry_repository.release.repository_id
  role       = "roles/artifactregistry.reader"
  member     = "serviceAccount:service-${local.staging.number}@serverless-robot-prod.iam.gserviceaccount.com"

  depends_on = [google_project_service.staging]
}

resource "google_artifact_registry_repository_iam_member" "release_reader_production_run_agent" {
  project    = local.infra.id
  location   = local.region
  repository = google_artifact_registry_repository.release.repository_id
  role       = "roles/artifactregistry.reader"
  member     = "serviceAccount:service-${local.production.number}@serverless-robot-prod.iam.gserviceaccount.com"

  depends_on = [google_project_service.production]
}

resource "google_artifact_registry_repository_iam_member" "release_reader_production_deploy" {
  project    = local.infra.id
  location   = local.region
  repository = google_artifact_registry_repository.release.repository_id
  role       = "roles/artifactregistry.reader"
  member     = google_service_account.gh_production_deploy.member
}

# Adds a tag; cannot move or delete one, nor push an image.
resource "google_project_iam_custom_role" "release_tagger" {
  project     = local.infra.id
  role_id     = "releaseTagger"
  title       = "Release tagger"
  description = "Adds prod- tags to images main built (release.tf)"
  permissions = ["artifactregistry.tags.create"]
}

resource "google_artifact_registry_repository_iam_member" "release_tagger_production_deploy" {
  project    = local.infra.id
  location   = local.region
  repository = google_artifact_registry_repository.release.repository_id
  role       = google_project_iam_custom_role.release_tagger.id
  member     = google_service_account.gh_production_deploy.member
}
