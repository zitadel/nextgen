# GitHub Actions signs in with its short-lived OIDC token. No key is stored.

resource "google_iam_workload_identity_pool" "github" {
  project                   = local.infra.id
  workload_identity_pool_id = "github"
  display_name              = "GitHub Actions"

  depends_on = [google_project_service.infra]
}

resource "google_iam_workload_identity_pool_provider" "nextgen" {
  project                            = local.infra.id
  workload_identity_pool_id          = google_iam_workload_identity_pool.github.workload_identity_pool_id
  workload_identity_pool_provider_id = "nextgen"
  display_name                       = "zitadel/nextgen"

  # Only tokens of this repository, by numeric id.
  attribute_condition = "assertion.repository_id == '${local.github_repository_id}' && assertion.repository_owner_id == '${local.github_owner_id}'"

  attribute_mapping = {
    "google.subject"          = "assertion.sub"
    "attribute.repository_id" = "assertion.repository_id"
    "attribute.ref"           = "assertion.ref"
    # "apply" only for infra.yml on main inside the infra environment,
    # "plan" for infra.yml on main outside it, "none" for everything else.
    "attribute.infra" = "assertion.workflow_ref == '${local.github_infra_workflow}' ? (has(assertion.environment) && assertion.environment == '${local.github_infra_environment}' ? 'apply' : 'plan') : 'none'"
    # Nothing uses it any more. Kept as it is live, so the removal does not
    # change the sign-in it runs with.
    "attribute.deploy" = "assertion.workflow_ref == '${local.github_staging_workflow}' ? 'staging' : 'none'"
  }

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }
}

locals {
  wif_pool = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}"
}
