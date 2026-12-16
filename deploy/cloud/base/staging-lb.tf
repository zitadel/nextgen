# Staging's global load balancer: one URL map in front of the four Cloud Run
# services, with Cloud CDN and Cloud Armor. The routes come from vercel.json
# by the router's own reading of it (apps/api/cmd/cloud-router, urlmap):
# staging-routes.json is that output, and the router's tests fail when it
# no longer matches vercel.json. Regenerate it with
#
#   go test ./cmd/cloud-router -run TestURLMapMatchesTheCommittedStagingRoutes -update
#
# from apps/api.

locals {
  staging_routes = jsondecode(file("${path.module}/staging-routes.json"))

  # One route rule per match, in vercel.json's order: a URL map tries rules
  # by priority, and the first that matches wins, as on Vercel.
  staging_route_rules = flatten([
    for route in local.staging_routes.routes : [
      for match in route.matches : {
        service  = try(route.service, null)
        redirect = try(route.redirect, null)
        match    = match
      }
    ]
  ])

  staging_services = toset(["server", "cloud-functions", "docs", "website"])

  # Browsers keep to HTTPS for two years, as Vercel tells them.
  staging_hsts = "Strict-Transport-Security: max-age=63072000"
}

resource "google_compute_global_address" "staging" {
  project = local.staging.id
  name    = "staging"

  depends_on = [google_project_service.staging]
}

# A serverless NEG names a Cloud Run service; cloud-staging.yml creates the
# services, and a NEG may exist before its service does.
resource "google_compute_region_network_endpoint_group" "staging" {
  for_each = local.staging_services

  project               = local.staging.id
  name                  = "staging-${each.key}"
  region                = local.region
  network_endpoint_type = "SERVERLESS"

  cloud_run {
    service = each.key
  }

  depends_on = [google_project_service.staging]
}

resource "google_compute_backend_service" "staging" {
  for_each = local.staging_services

  project               = local.staging.id
  name                  = "staging-${each.key}"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  protocol              = "HTTPS"
  security_policy       = google_compute_security_policy.staging.id

  backend {
    group = google_compute_region_network_endpoint_group.staging[each.key].id
  }

  # The CDN caches only what a service marks public (Cache-Control), so
  # signed-in pages and API answers pass through untouched.
  enable_cdn = true
  cdn_policy {
    cache_mode                   = "USE_ORIGIN_HEADERS"
    signed_url_cache_max_age_sec = 0
    cache_key_policy {
      include_host         = true
      include_protocol     = true
      include_query_string = true
    }
  }

  # Says per response whether the CDN served it (hit, miss, revalidated,
  # stale, uncacheable) and from which cache.
  custom_response_headers = [
    "X-Cache-Status: {cdn_cache_status}",
    "X-Cache-Id: {cdn_cache_id}",
    local.staging_hsts,
  ]

  log_config {
    enable      = true
    sample_rate = 1
  }
}

resource "google_compute_url_map" "staging" {
  project         = local.staging.id
  name            = "staging"
  default_service = google_compute_backend_service.staging[local.staging_routes.default_service].id

  host_rule {
    hosts        = ["*"]
    path_matcher = "vercel"
  }

  path_matcher {
    name            = "vercel"
    default_service = google_compute_backend_service.staging[local.staging_routes.default_service].id

    # vercel.json's headers for every path.
    header_action {
      dynamic "response_headers_to_add" {
        for_each = local.staging_routes.headers
        content {
          header_name  = response_headers_to_add.value.key
          header_value = response_headers_to_add.value.value
          replace      = true
        }
      }
    }

    # The hashed assets come from the bucket (staging-assets.tf), ahead of
    # every rule vercel.json makes.
    dynamic "route_rules" {
      for_each = local.asset_prefixes
      content {
        priority = route_rules.key + 1
        service  = google_compute_backend_bucket.staging_assets.id
        match_rules {
          prefix_match = route_rules.value
        }
      }
    }

    dynamic "route_rules" {
      for_each = local.staging_route_rules
      content {
        priority = (route_rules.key + 1) * 10
        service  = route_rules.value.service == null ? null : google_compute_backend_service.staging[route_rules.value.service].id

        match_rules {
          full_path_match     = try(route_rules.value.match.full, null)
          prefix_match        = try(route_rules.value.match.prefix, null)
          path_template_match = try(route_rules.value.match.template, null)
        }

        dynamic "url_redirect" {
          for_each = route_rules.value.redirect == null ? [] : [route_rules.value.redirect]
          content {
            path_redirect          = try(url_redirect.value.path, null)
            prefix_redirect        = try(url_redirect.value.prefix, null)
            redirect_response_code = url_redirect.value.permanent ? "PERMANENT_REDIRECT" : "TEMPORARY_REDIRECT"
            strip_query            = false
          }
        }
      }
    }
  }
}

# Google issues the certificate once staging.zitadel.io's A record points
# at the address above.
resource "google_compute_managed_ssl_certificate" "staging" {
  project = local.staging.id
  name    = "staging"

  managed {
    domains = [local.staging.domain]
  }

  depends_on = [google_project_service.staging]
}

# TLS 1.2 and up with forward-secret ciphers only; Google's default policy
# still accepts TLS 1.0.
resource "google_compute_ssl_policy" "staging" {
  project         = local.staging.id
  name            = "staging"
  profile         = "MODERN"
  min_tls_version = "TLS_1_2"

  depends_on = [google_project_service.staging]
}

resource "google_compute_target_https_proxy" "staging" {
  project          = local.staging.id
  name             = "staging"
  url_map          = google_compute_url_map.staging.id
  ssl_certificates = [google_compute_managed_ssl_certificate.staging.id]
  ssl_policy       = google_compute_ssl_policy.staging.id
}

resource "google_compute_global_forwarding_rule" "staging_https" {
  project               = local.staging.id
  name                  = "staging-https"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  ip_address            = google_compute_global_address.staging.id
  port_range            = "443"
  target                = google_compute_target_https_proxy.staging.id
}

# Plain HTTP only redirects to HTTPS.
resource "google_compute_url_map" "staging_http" {
  project = local.staging.id
  name    = "staging-http"

  default_url_redirect {
    https_redirect         = true
    redirect_response_code = "MOVED_PERMANENTLY_DEFAULT"
    strip_query            = false
  }

  depends_on = [google_project_service.staging]
}

resource "google_compute_target_http_proxy" "staging" {
  project = local.staging.id
  name    = "staging-http"
  url_map = google_compute_url_map.staging_http.id
}

resource "google_compute_global_forwarding_rule" "staging_http" {
  project               = local.staging.id
  name                  = "staging-http"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  ip_address            = google_compute_global_address.staging.id
  port_range            = "80"
  target                = google_compute_target_http_proxy.staging.id
}

# Abuse protection only (counts are approximate and per region): a client
# that sends more than 600 requests a minute gets 429 until it slows down.
# Per-project limits belong in the server.
resource "google_compute_security_policy" "staging" {
  project = local.staging.id
  name    = "staging"
  type    = "CLOUD_ARMOR"

  rule {
    priority = 1000
    action   = "throttle"
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
    rate_limit_options {
      conform_action = "allow"
      exceed_action  = "deny(429)"
      enforce_on_key = "IP"
      rate_limit_threshold {
        count        = 600
        interval_sec = 60
      }
    }
    description = "Throttle any one IP above 600 requests a minute"
  }

  rule {
    priority = 2147483647
    action   = "allow"
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
    description = "Default: allow"
  }

  depends_on = [google_project_service.staging]
}
