# A cell calls the platform's own URL (NEXTGEN_CELL_PLATFORM_URL), never the
# load balancer, which refuses /_cp. The platform's ingress admits only the
# load balancer and the project's VPC, so each cell sends all its traffic
# through a subnet in its region (Direct VPC egress), and out to the internet
# through Cloud NAT.

resource "google_compute_network" "cells" {
  name                    = "cells-trial"
  auto_create_subnetworks = false

  depends_on = [google_project_service.cells]
}

resource "google_compute_subnetwork" "cells" {
  for_each = local.egress_regions

  name                     = "cells-trial-${each.key}"
  region                   = each.key
  network                  = google_compute_network.cells.id
  ip_cidr_range            = cidrsubnet("10.64.0.0/12", 8, index(sort(tolist(local.egress_regions)), each.key))
  private_ip_google_access = true
}

resource "google_compute_router" "cells" {
  for_each = local.egress_regions

  name    = "cells-trial-${each.key}"
  region  = each.key
  network = google_compute_network.cells.id
}

resource "google_compute_router_nat" "cells" {
  for_each = local.egress_regions

  name                               = "cells-trial-${each.key}"
  region                             = each.key
  router                             = google_compute_router.cells[each.key].name
  nat_ip_allocate_option             = "AUTO_ONLY"
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"
}
