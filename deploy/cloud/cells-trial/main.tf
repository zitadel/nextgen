# The cells try-out (docs/design/cloud/cells-global-load-balancer.md, step 5):
# the platform and every cell in deploy/cells/cells.json, each a Cloud Run
# service in its own region with a database of its own, behind one global
# load balancer whose URL map is deploy/cells/urlmap.json. Adding a cell is
# an entry in cells.json, the URL map regenerated, and `tofu apply`.
#
# OpenTofu makes the infrastructure and the empty secrets; set-secrets.sh
# fills them, and deploy.sh runs the Cloud Run services, as deploy/cloud
# does for staging. Nothing here reads a secret's value.

locals {
  urlmap = jsondecode(file("${path.module}/../../cells/urlmap.json"))

  # Every cell, the platform's built-in one first, by id; service is the
  # Cloud Run service that runs it (the platform's for the built-in cell).
  cells    = { for c in local.urlmap.cells : c.id => c }
  platform = local.urlmap.cells[0]
  remote   = { for id, c in local.cells : id => c if id != local.platform.id }

  # Every backend service of the URL map, with its cells.
  backends = { for b in local.urlmap.backends : b.name => b.cells }

  # The regions the remote cells run in: each needs a subnet for Direct VPC
  # egress, through which a cell reaches the platform's internal ingress.
  egress_regions = toset([for c in local.remote : c.region])
}

resource "google_project_service" "cells" {
  for_each = toset([
    "compute.googleapis.com",
    "logging.googleapis.com",
    "run.googleapis.com",
    "sqladmin.googleapis.com",
    "secretmanager.googleapis.com",
  ])

  service            = each.key
  disable_on_destroy = false
}
