# The global load balancer: one URL map in front of the four Cloud Run
# services, with Cloud CDN and Cloud Armor.
#
# On the environment's own hostname it routes as vercel.json does, by the
# router's own reading of the file (apps/api/cmd/cloud-router, urlmap):
# routes.json is that output, and the router's tests fail when it no longer
# matches vercel.json. Regenerate it with
#
#   go test ./cmd/cloud-router -run TestURLMapMatchesTheCommittedRoutes -update
#
# from apps/api. Every other hostname is a project's, by default or as the
# customer's own domain, and goes to the server with all its paths: the
# server knows whose it is. A new one needs a certificate (certificates.tf)
# and no rule here.

locals {
  routes = jsondecode(file("${path.module}/routes.json"))

  # One route rule per match, in vercel.json's order: a URL map tries rules
  # by priority, and the first that matches wins, as on Vercel.
  route_rules = flatten([
    for route in local.routes.routes : [
      for match in route.matches : {
        service  = try(route.service, null)
        redirect = try(route.redirect, null)
        match    = match
      }
    ]
  ])

  # The hashed assets the bucket serves (assets.tf), ahead of every rule
  # vercel.json makes:
  #
  #   /_next/static/        website (Next.js)
  #   /docs/_next/static/   docs (Next.js, basePath /docs)
  #   /console/assets/      console (Vite)
  asset_prefixes = ["/_next/static/", "/docs/_next/static/", "/console/assets/"]

  response_headers = concat(
    [
      # Whether the CDN served the response (hit, miss, revalidated, stale,
      # uncacheable) and from which cache.
      "X-Cache-Status: {cdn_cache_status}",
      "X-Cache-Id: {cdn_cache_id}",
      # Browsers keep to HTTPS for two years, as Vercel tells them.
      "Strict-Transport-Security: max-age=63072000",
    ],
    # Every environment runs the same images, whose robots.txt lets crawlers
    # in. This keeps what they find on staging out of search results.
    var.env == "production" ? [] : ["X-Robots-Tag: noindex"],
  )
}

resource "google_compute_global_address" "lb" {
  project = local.project
  name    = var.env

  depends_on = [google_project_service.apis]
}

# A serverless NEG names a Cloud Run service; the deploy workflow creates
# the services, and a NEG may exist before its service does.
resource "google_compute_region_network_endpoint_group" "service" {
  for_each = toset(["server", "cloud-functions", "docs", "website"])

  project               = local.project
  name                  = "${var.env}-${each.key}"
  region                = local.region
  network_endpoint_type = "SERVERLESS"

  cloud_run {
    service = each.key
  }

  depends_on = [google_project_service.apis]
}

resource "google_compute_backend_service" "service" {
  for_each = google_compute_region_network_endpoint_group.service

  project               = local.project
  name                  = each.value.name
  load_balancing_scheme = "EXTERNAL_MANAGED"
  protocol              = "HTTPS"
  security_policy       = google_compute_security_policy.lb.id

  backend {
    group = each.value.id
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

  custom_response_headers = local.response_headers

  log_config {
    enable      = true
    sample_rate = 1
  }
}

resource "google_compute_url_map" "https" {
  project         = local.project
  name            = var.env
  default_service = google_compute_backend_service.service["server"].id

  host_rule {
    # Some clients send the port with the hostname.
    hosts        = [local.env.domain, "${local.env.domain}:443"]
    path_matcher = "vercel"
  }

  path_matcher {
    name            = "vercel"
    default_service = google_compute_backend_service.service[local.routes.default_service].id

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

    dynamic "route_rules" {
      for_each = local.asset_prefixes
      content {
        priority = route_rules.key + 1
        service  = google_compute_backend_bucket.assets.id
        match_rules {
          prefix_match = route_rules.value
        }
      }
    }

    dynamic "route_rules" {
      for_each = local.route_rules
      content {
        priority = (route_rules.key + 1) * 10
        service  = route_rules.value.service == null ? null : google_compute_backend_service.service[route_rules.value.service].id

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

# TLS 1.2 and up with forward-secret ciphers only; Google's default policy
# still accepts TLS 1.0.
resource "google_compute_ssl_policy" "lb" {
  project         = local.project
  name            = var.env
  profile         = "MODERN"
  min_tls_version = "TLS_1_2"

  depends_on = [google_project_service.apis]
}

resource "google_compute_target_https_proxy" "https" {
  project         = local.project
  name            = var.env
  url_map         = google_compute_url_map.https.id
  certificate_map = "//certificatemanager.googleapis.com/${google_certificate_manager_certificate_map.lb.id}"
  ssl_policy      = google_compute_ssl_policy.lb.id
}

resource "google_compute_global_forwarding_rule" "https" {
  project               = local.project
  name                  = "${var.env}-https"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  ip_address            = google_compute_global_address.lb.id
  port_range            = "443"
  target                = google_compute_target_https_proxy.https.id
}

# Plain HTTP only redirects to HTTPS.
resource "google_compute_url_map" "http" {
  project = local.project
  name    = "${var.env}-http"

  default_url_redirect {
    https_redirect         = true
    redirect_response_code = "MOVED_PERMANENTLY_DEFAULT"
    strip_query            = false
  }

  depends_on = [google_project_service.apis]
}

resource "google_compute_target_http_proxy" "http" {
  project = local.project
  name    = "${var.env}-http"
  url_map = google_compute_url_map.http.id
}

resource "google_compute_global_forwarding_rule" "http" {
  project               = local.project
  name                  = "${var.env}-http"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  ip_address            = google_compute_global_address.lb.id
  port_range            = "80"
  target                = google_compute_target_http_proxy.http.id
}

# Abuse protection only: what one address may send in a minute, as on Vercel
# (docs/runbooks/cloud.md, "Firewall rules"). More gets 429 until it slows
# down. Counts are approximate, per region and per service. Per-project
# limits belong in the server.
locals {
  # Ahead of the limit on everything: the first rule that matches a request
  # counts it.
  limits = [
    {
      # createProject and getProjectClaimWindow take no credential.
      name  = "credential-free operations"
      count = 30
      match = join(" || ", [
        "(request.method == 'POST' && request.path.urlDecode().matches(r'^(/api/v1)?/projects$'))",
        "request.path.urlDecode().matches(r'^(/api/v1)?/projects/[^/]+/claim/window$')",
      ])
    },
    {
      name  = "account provisioning"
      count = 20
      match = "request.method == 'POST' && request.path.urlDecode().matches(r'^/cloud/api/account/ensure$')"
    },
    {
      name  = "telemetry proxy"
      count = 300
      match = "request.path.urlDecode().startsWith('/telemetry/mixpanel/')"
    },
  ]
}

resource "google_compute_security_policy" "lb" {
  project = local.project
  name    = var.env
  type    = "CLOUD_ARMOR"

  dynamic "rule" {
    for_each = local.limits
    content {
      priority    = (rule.key + 1) * 100
      action      = "throttle"
      description = "${rule.value.name}: ${rule.value.count} requests a minute per address"
      match {
        expr {
          expression = rule.value.match
        }
      }
      rate_limit_options {
        conform_action = "allow"
        exceed_action  = "deny(429)"
        enforce_on_key = "IP"
        rate_limit_threshold {
          count        = rule.value.count
          interval_sec = 60
        }
      }
    }
  }

  # One address can be a whole office, or an app's server that sends all of
  # its visitors' sign-ins.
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
        count        = 3000
        interval_sec = 60
      }
    }
    description = "everything else: 3000 requests a minute per address"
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

  depends_on = [google_project_service.apis]
}
