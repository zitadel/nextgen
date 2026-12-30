# Production's global load balancer on preview.zitadel.com: staging's
# (staging-lb.tf), routed as vercel.json routes (lb.tf), with one
# difference. The certificate comes from Certificate Manager with DNS
# authorization, so Google issues it before the domain's A record moves
# here: the first deploy is checked at the balancer's address
# (CLOUD_PRODUCTION_ADDRESS, cloud-production.yml), and the switch from
# Vercel needs no wait for a certificate.

resource "google_compute_global_address" "production" {
  project = local.production.id
  name    = "production"

  depends_on = [google_project_service.production]
}

# A serverless NEG names a Cloud Run service; cloud-production.yml creates
# the services, and a NEG may exist before its service does.
resource "google_compute_region_network_endpoint_group" "production" {
  for_each = local.lb_services

  project               = local.production.id
  name                  = "production-${each.key}"
  region                = local.region
  network_endpoint_type = "SERVERLESS"

  cloud_run {
    service = each.key
  }

  depends_on = [google_project_service.production]
}

resource "google_compute_backend_service" "production" {
  for_each = local.lb_services

  project               = local.production.id
  name                  = "production-${each.key}"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  protocol              = "HTTPS"
  security_policy       = google_compute_security_policy.production.id

  backend {
    group = google_compute_region_network_endpoint_group.production[each.key].id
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

  custom_response_headers = [
    "X-Cache-Status: {cdn_cache_status}",
    "X-Cache-Id: {cdn_cache_id}",
    local.hsts,
  ]

  log_config {
    enable      = true
    sample_rate = 1
  }
}

resource "google_compute_url_map" "production" {
  project         = local.production.id
  name            = "production"
  default_service = google_compute_backend_service.production[local.routes.default_service].id

  host_rule {
    hosts        = ["*"]
    path_matcher = "vercel"
  }

  path_matcher {
    name            = "vercel"
    default_service = google_compute_backend_service.production[local.routes.default_service].id

    # vercel.json's headers for every path.
    header_action {
      dynamic "response_headers_to_add" {
        for_each = local.routes.headers
        content {
          header_name  = response_headers_to_add.value.key
          header_value = response_headers_to_add.value.value
          replace      = true
        }
      }
    }

    # The hashed assets come from the bucket (production-assets.tf), ahead
    # of every rule vercel.json makes.
    dynamic "route_rules" {
      for_each = local.asset_prefixes
      content {
        priority = route_rules.key + 1
        service  = google_compute_backend_bucket.production_assets.id
        match_rules {
          prefix_match = route_rules.value
        }
      }
    }

    dynamic "route_rules" {
      for_each = local.route_rules
      content {
        priority = (route_rules.key + 1) * 10
        service  = route_rules.value.service == null ? null : google_compute_backend_service.production[route_rules.value.service].id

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

# Google proves the domain by a CNAME under _acme-challenge (the output
# production_dns_records), set once in the zone by hand, and renews the
# certificate through it for as long as the record stays.
resource "google_certificate_manager_dns_authorization" "production" {
  project = local.production.id
  name    = "production"
  domain  = local.production.domain

  depends_on = [google_project_service.production]
}

resource "google_certificate_manager_certificate" "production" {
  project = local.production.id
  name    = "production"

  managed {
    domains            = [local.production.domain]
    dns_authorizations = [google_certificate_manager_dns_authorization.production.id]
  }
}

resource "google_certificate_manager_certificate_map" "production" {
  project = local.production.id
  name    = "production"

  depends_on = [google_project_service.production]
}

resource "google_certificate_manager_certificate_map_entry" "production" {
  project      = local.production.id
  name         = "production"
  map          = google_certificate_manager_certificate_map.production.name
  hostname     = local.production.domain
  certificates = [google_certificate_manager_certificate.production.id]
}

# TLS 1.2 and up with forward-secret ciphers only; Google's default policy
# still accepts TLS 1.0.
resource "google_compute_ssl_policy" "production" {
  project         = local.production.id
  name            = "production"
  profile         = "MODERN"
  min_tls_version = "TLS_1_2"

  depends_on = [google_project_service.production]
}

resource "google_compute_target_https_proxy" "production" {
  project         = local.production.id
  name            = "production"
  url_map         = google_compute_url_map.production.id
  certificate_map = "//certificatemanager.googleapis.com/${google_certificate_manager_certificate_map.production.id}"
  ssl_policy      = google_compute_ssl_policy.production.id
}

resource "google_compute_global_forwarding_rule" "production_https" {
  project               = local.production.id
  name                  = "production-https"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  ip_address            = google_compute_global_address.production.id
  port_range            = "443"
  target                = google_compute_target_https_proxy.production.id
}

# Plain HTTP only redirects to HTTPS.
resource "google_compute_url_map" "production_http" {
  project = local.production.id
  name    = "production-http"

  default_url_redirect {
    https_redirect         = true
    redirect_response_code = "MOVED_PERMANENTLY_DEFAULT"
    strip_query            = false
  }

  depends_on = [google_project_service.production]
}

resource "google_compute_target_http_proxy" "production" {
  project = local.production.id
  name    = "production-http"
  url_map = google_compute_url_map.production_http.id
}

resource "google_compute_global_forwarding_rule" "production_http" {
  project               = local.production.id
  name                  = "production-http"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  ip_address            = google_compute_global_address.production.id
  port_range            = "80"
  target                = google_compute_target_http_proxy.production.id
}

# Abuse protection only, as staging's: a client that sends more than 600
# requests a minute gets 429 until it slows down. Per-project limits belong
# in the server.
resource "google_compute_security_policy" "production" {
  project = local.production.id
  name    = "production"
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

  depends_on = [google_project_service.production]
}
