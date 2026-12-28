output "url" {
  description = "The one public origin: every server's NEXTGEN_SERVER_PUBLIC_BASE, and CELLS_URL for pnpm e2e:cells."
  value       = var.domain == "" ? "http://${google_compute_global_address.cells.address}" : "https://${var.domain}"
}

output "cells" {
  description = "Per cell: its service, region, service account, Cloud SQL connection and egress subnet; what deploy.sh renders the services with."
  value = {
    for id, c in local.cells : id => {
      service         = c.service
      region          = c.region
      role            = id == local.platform.id ? "platform" : "cell"
      service_account = google_service_account.cell[id].email
      sql_connection  = google_sql_database_instance.cell[id].connection_name
      subnet          = try(google_compute_subnetwork.cells[c.region].name, "")
    }
  }
}

output "project" {
  description = "The project everything is in, the only one deploy.sh touches."
  value       = var.project
}

output "network" {
  value = google_compute_network.cells.name
}
