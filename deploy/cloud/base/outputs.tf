# What the workflows need. None of it is secret.

output "workload_identity_provider" {
  value = google_iam_workload_identity_pool_provider.nextgen.name
}

output "service_accounts" {
  value = {
    gh_preview_deploy = google_service_account.gh_preview_deploy.email
    tf_plan           = google_service_account.tf_plan.email
    tf_apply          = google_service_account.tf_apply.email
    preview_run       = google_service_account.preview_run.email
    gh_staging_deploy = google_service_account.gh_staging_deploy.email
    staging_run       = google_service_account.staging_run.email
  }
}

output "registry" {
  value = "${local.region}-docker.pkg.dev/${local.infra.id}/${google_artifact_registry_repository.cloud.repository_id}"
}

output "preview_sql_connection_name" {
  value = google_sql_database_instance.preview.connection_name
}

output "staging_sql_connection_name" {
  value = google_sql_database_instance.staging.connection_name
}

# staging.zitadel.io's A record points here.
output "staging_address" {
  value = google_compute_global_address.staging.address
}
