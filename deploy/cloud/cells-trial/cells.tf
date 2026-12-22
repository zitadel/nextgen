# Per cell, the platform's built-in one included: who it runs as, its
# database, its secrets and its way in from the load balancer.

resource "google_service_account" "cell" {
  for_each = local.cells

  account_id   = "cells-${each.key}"
  display_name = "Cells try-out: ${each.key} (${each.value.service})"
}

resource "google_project_iam_member" "cell_sql" {
  for_each = local.cells

  project = var.project
  role    = "roles/cloudsql.client"
  member  = google_service_account.cell[each.key].member
}

# The smallest instance: a try-out, deleted with `tofu destroy`.
resource "google_sql_database_instance" "cell" {
  for_each = local.cells

  name                = "cells-${each.key}"
  region              = each.value.region
  database_version    = "POSTGRES_17"
  deletion_protection = false

  settings {
    tier              = "db-f1-micro"
    edition           = "ENTERPRISE"
    availability_type = "ZONAL"
    disk_size         = 10

    ip_configuration {
      ipv4_enabled = true # reached through the Cloud SQL connector only
      ssl_mode     = "ENCRYPTED_ONLY"
    }
  }

  depends_on = [google_project_service.cells]
}

resource "google_sql_database" "cell" {
  for_each = local.cells

  name     = "zitadel"
  instance = google_sql_database_instance.cell[each.key].name
}

# The secrets each service reads; set-secrets.sh adds their versions.
locals {
  cell_secrets = merge(
    { for id, _ in local.cells : "${id}-db-url" => id },
    { for id, _ in local.cells : "${id}-config" => id },
    { for id, _ in local.remote : "${id}-join-token" => id },
    { "${local.platform.id}-root-user" = local.platform.id },
  )
}

resource "google_secret_manager_secret" "cell" {
  for_each = local.cell_secrets

  secret_id = "cells-${each.key}"

  replication {
    auto {}
  }

  depends_on = [google_project_service.cells]
}

resource "google_secret_manager_secret_iam_member" "cell" {
  for_each = local.cell_secrets

  secret_id = google_secret_manager_secret.cell[each.key].id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.cell[each.value].member
}

# A serverless NEG names a Cloud Run service by name; deploy.sh creates the
# services, and a NEG may exist before its service does.
resource "google_compute_region_network_endpoint_group" "cell" {
  for_each = local.cells

  name                  = "cells-${each.key}"
  region                = each.value.region
  network_endpoint_type = "SERVERLESS"

  cloud_run {
    service = each.value.service
  }

  depends_on = [google_project_service.cells]
}
