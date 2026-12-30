# The identities GitHub Actions acts as. All live in zitadel-cloud-infra.

resource "google_service_account" "gh_preview_deploy" {
  project      = local.infra.id
  account_id   = "gh-preview-deploy"
  display_name = "GitHub: deploy and delete previews"

  depends_on = [google_project_service.infra]
}

# What it may do in staging is staging's own to say
# (deploy/cloud/environment/project.tf), and likewise in production.
resource "google_service_account" "gh_staging_deploy" {
  project      = local.infra.id
  account_id   = "gh-staging-deploy"
  display_name = "GitHub: build main and deploy staging"

  depends_on = [google_project_service.infra]
}

# Builds nothing: it rolls images main's build pushed (release.tf).
resource "google_service_account" "gh_production_deploy" {
  project      = local.infra.id
  account_id   = "gh-production-deploy"
  display_name = "GitHub: deploy production"

  depends_on = [google_project_service.infra]
}

resource "google_service_account" "tf_plan" {
  project      = local.infra.id
  account_id   = "tf-plan"
  display_name = "GitHub: OpenTofu plan (read-only)"

  depends_on = [google_project_service.infra]
}

resource "google_service_account" "tf_apply" {
  project      = local.infra.id
  account_id   = "tf-apply"
  display_name = "GitHub: OpenTofu apply (main, infra environment)"

  depends_on = [google_project_service.infra]
}

# Any workflow of this repository may deploy previews: the preview project
# is untrusted and holds test keys only. Fork PRs get no token.
resource "google_service_account_iam_member" "gh_preview_deploy_wif" {
  service_account_id = google_service_account.gh_preview_deploy.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "${local.wif_pool}/attribute.repository_id/${local.github_repository_id}"
}

# cloud-staging.yml on main only.
resource "google_service_account_iam_member" "gh_staging_deploy_wif" {
  service_account_id = google_service_account.gh_staging_deploy.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "${local.wif_pool}/attribute.deploy/staging"
}

# cloud-production.yml on main, inside the production environment only.
resource "google_service_account_iam_member" "gh_production_deploy_wif" {
  service_account_id = google_service_account.gh_production_deploy.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "${local.wif_pool}/attribute.deploy/production"
}

# infra.yml on main only.
resource "google_service_account_iam_member" "tf_plan_wif" {
  service_account_id = google_service_account.tf_plan.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "${local.wif_pool}/attribute.infra/plan"
}

# infra.yml on main, inside the infra environment only.
resource "google_service_account_iam_member" "tf_apply_wif" {
  service_account_id = google_service_account.tf_apply.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "${local.wif_pool}/attribute.infra/apply"
}

# tf-plan reads, never writes. Viewer does not read secret values. Neither
# tf-plan nor tf-apply reaches production until someone grants it by hand
# (deploy/cloud/environment/README.md): this root never touches that project.
resource "google_project_iam_member" "tf_plan" {
  for_each = {
    for pair in setproduct([local.infra.id, local.preview.id, local.staging], ["roles/viewer", "roles/iam.securityReviewer"]) :
    "${pair[0]}/${pair[1]}" => { project = pair[0], role = pair[1] }
  }

  project = each.value.project
  role    = each.value.role
  member  = google_service_account.tf_plan.member
}

resource "google_storage_bucket_iam_member" "tf_plan_state" {
  bucket = google_storage_bucket.tfstate.name
  role   = "roles/storage.objectViewer"
  member = google_service_account.tf_plan.member
}

# An identity that manages access can grant itself anything, so tf-apply is
# Owner on purpose. The guard is who can use it: infra.yml, on main, in the
# infra environment.
resource "google_project_iam_member" "tf_apply" {
  for_each = toset([local.infra.id, local.preview.id, local.staging])

  project = each.value
  role    = "roles/owner"
  member  = google_service_account.tf_apply.member
}

# PR builds push, preview's Cloud Run pulls. Prod will deploy only digests
# a main build produced, so a PR push cannot reach prod.
resource "google_artifact_registry_repository_iam_member" "cloud_writer" {
  project    = local.infra.id
  location   = local.region
  repository = google_artifact_registry_repository.cloud.repository_id
  role       = "roles/artifactregistry.writer"
  member     = google_service_account.gh_preview_deploy.member
}

resource "google_artifact_registry_repository_iam_member" "cloud_reader_preview_run_agent" {
  project    = local.infra.id
  location   = local.region
  repository = google_artifact_registry_repository.cloud.repository_id
  role       = "roles/artifactregistry.reader"
  member     = "serviceAccount:service-${local.preview.number}@serverless-robot-prod.iam.gserviceaccount.com"

  # The agent exists once the Cloud Run API is on in preview.
  depends_on = [google_project_service.preview]
}
