# One global load balancer for every cell. Its URL map is
# deploy/cells/urlmap.json, which `nextgen-router cells-urlmap` writes from
# cells.json and which the router runs locally, so Compose, the e2e lane and
# this load balancer route by the same rules.

resource "google_compute_global_address" "cells" {
  name = "cells-trial"

  depends_on = [google_project_service.cells]
}

# One backend service per backend of the URL map: one per cell, the
# platform's, and cells-nearest, which holds the platform's cell and every
# cell marked nearest. With several regions' NEGs the load balancer sends a
# request to the nearest healthy one.
resource "google_compute_backend_service" "cells" {
  for_each = local.backends

  name                  = "cells-${each.key}"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  protocol              = "HTTPS"

  dynamic "backend" {
    for_each = toset(each.value)
    content {
      group = google_compute_region_network_endpoint_group.cell[backend.value].id
    }
  }

  log_config {
    enable      = true
    sample_rate = 1
  }
}

resource "google_compute_url_map" "cells" {
  name            = "cells-trial"
  default_service = google_compute_backend_service.cells[local.urlmap.default_service].id

  host_rule {
    hosts        = ["*"]
    path_matcher = "cells"
  }

  path_matcher {
    name            = "cells"
    default_service = google_compute_backend_service.cells[local.urlmap.default_service].id

    # Headers a server takes only from another server.
    header_action {
      request_headers_to_remove = local.urlmap.request_headers_to_remove
    }

    dynamic "route_rules" {
      for_each = local.urlmap.route_rules
      content {
        priority = route_rules.value.priority
        # An aborting rule still names a service, which it never reaches.
        service = google_compute_backend_service.cells[try(route_rules.value.service, local.urlmap.default_service)].id

        dynamic "match_rules" {
          for_each = route_rules.value.match_rules
          content {
            full_path_match     = try(match_rules.value.full, null)
            prefix_match        = try(match_rules.value.prefix, null)
            path_template_match = try(match_rules.value.template, null)

            dynamic "header_matches" {
              for_each = try(match_rules.value.headers, [])
              content {
                header_name   = header_matches.value.name
                exact_match   = try(header_matches.value.exact, null)
                prefix_match  = try(header_matches.value.prefix, null)
                present_match = try(header_matches.value.present, null)
              }
            }

            dynamic "query_parameter_matches" {
              for_each = try(match_rules.value.query, [])
              content {
                name          = query_parameter_matches.value.name
                exact_match   = try(query_parameter_matches.value.exact, null)
                present_match = try(query_parameter_matches.value.present, null)
              }
            }
          }
        }

        dynamic "route_action" {
          for_each = try(route_rules.value.abort_status, 0) == 0 ? [] : [route_rules.value.abort_status]
          content {
            fault_injection_policy {
              abort {
                http_status = route_action.value
                percentage  = 100
              }
            }
          }
        }
      }
    }
  }
}

# With a domain: HTTPS with a Google-managed certificate, once the domain's
# A record points at the address. Without: plain HTTP on the address, for a
# try-out with test data only.
resource "google_compute_managed_ssl_certificate" "cells" {
  count = var.domain == "" ? 0 : 1

  name = "cells-trial"

  managed {
    domains = [var.domain]
  }
}

resource "google_compute_target_https_proxy" "cells" {
  count = var.domain == "" ? 0 : 1

  name             = "cells-trial"
  url_map          = google_compute_url_map.cells.id
  ssl_certificates = [google_compute_managed_ssl_certificate.cells[0].id]
}

resource "google_compute_global_forwarding_rule" "cells_https" {
  count = var.domain == "" ? 0 : 1

  name                  = "cells-trial-https"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  ip_address            = google_compute_global_address.cells.id
  port_range            = "443"
  target                = google_compute_target_https_proxy.cells[0].id
}

resource "google_compute_target_http_proxy" "cells" {
  count = var.domain == "" ? 1 : 0

  name    = "cells-trial-http"
  url_map = google_compute_url_map.cells.id
}

resource "google_compute_global_forwarding_rule" "cells_http" {
  count = var.domain == "" ? 1 : 0

  name                  = "cells-trial-http"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  ip_address            = google_compute_global_address.cells.id
  port_range            = "80"
  target                = google_compute_target_http_proxy.cells[0].id
}
