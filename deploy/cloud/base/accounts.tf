# The identities GitHub Actions acts as. All live in zitadel-cloud-infra.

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

# tf-plan reads, never writes. Viewer does not read secret values.
resource "google_project_iam_member" "tf_plan" {
  for_each = {
    for pair in setproduct([local.infra.id, local.preview.id, local.staging.id], ["roles/viewer", "roles/iam.securityReviewer"]) :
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
# infra environment. It has no role on zitadel-cloud-production, where
# nothing was ever created.
resource "google_project_iam_member" "tf_apply" {
  for_each = toset([local.infra.id, local.preview.id, local.staging.id])

  project = each.value
  role    = "roles/owner"
  member  = google_service_account.tf_apply.member
}
