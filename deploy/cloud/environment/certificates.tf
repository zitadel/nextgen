# The certificates of the environment's own names, in the load balancer's
# certificate map. Google proves a name by a CNAME under _acme-challenge
# (the output dns_records), set once in the zone by hand, so it can issue
# the certificate before the name points here, and renews it through the
# record for as long as that stays.
#
# A customer's own domain adds an authorization, a certificate and an entry
# in the same map while the cloud runs, one set per hostname. That is no
# work for OpenTofu, which leaves entries it did not make alone (README.md,
# "Projects' hostnames").

locals {
  # The hostname each certificate is for, and the domain that proves it: a
  # wildcard's is the domain it stands under.
  certificates = merge(
    { (var.env) = { hostname = local.env.domain, proof = local.env.domain } },
    local.env.projects_domain == null ? {} : {
      "${var.env}-projects" = { hostname = "*.${local.env.projects_domain}", proof = local.env.projects_domain }
    },
  )
}

resource "google_certificate_manager_dns_authorization" "own" {
  for_each = local.certificates

  project = local.project
  name    = each.key
  domain  = each.value.proof

  depends_on = [google_project_service.apis]
}

resource "google_certificate_manager_certificate" "own" {
  for_each = local.certificates

  project = local.project
  name    = each.key

  managed {
    domains            = [each.value.hostname]
    dns_authorizations = [google_certificate_manager_dns_authorization.own[each.key].id]
  }
}

resource "google_certificate_manager_certificate_map" "lb" {
  project = local.project
  name    = var.env

  depends_on = [google_project_service.apis]
}

resource "google_certificate_manager_certificate_map_entry" "own" {
  for_each = local.certificates

  project      = local.project
  name         = each.key
  map          = google_certificate_manager_certificate_map.lb.name
  hostname     = each.value.hostname
  certificates = [google_certificate_manager_certificate.own[each.key].id]
}
