# Applies each environment to a stand-in for Google: `tofu test` needs no
# credentials and creates nothing.

mock_provider "google" {
  # The provider checks these against what Google returns.
  mock_resource "google_service_account" {
    defaults = {
      name   = "projects/example/serviceAccounts/run@example.iam.gserviceaccount.com"
      member = "serviceAccount:run@example.iam.gserviceaccount.com"
    }
  }
  mock_resource "google_certificate_manager_dns_authorization" {
    defaults = {
      dns_resource_record = [{ name = "_acme-challenge.example.com.", type = "CNAME", data = "example.authorize.certificatemanager.goog." }]
    }
  }
}

run "staging" {
  variables {
    env = "staging"
  }

  assert {
    condition     = one(google_compute_url_map.https.host_rule).hosts == toset(["staging.zitadel.io", "staging.zitadel.io:443"])
    error_message = "vercel.json's routes are for the environment's own hostname only."
  }

  assert {
    condition     = google_compute_url_map.https.default_service == google_compute_backend_service.service["server"].id
    error_message = "Every other hostname is a project's, and the server answers it."
  }

  assert {
    condition     = one(google_compute_url_map.https.path_matcher).default_service == google_compute_backend_service.service["website"].id
    error_message = "What no route of vercel.json takes is the website's, on the environment's own hostname."
  }

  assert {
    condition = { for entry in google_certificate_manager_certificate_map_entry.own : entry.hostname => entry.map } == {
      "staging.zitadel.io"            = google_certificate_manager_certificate_map.lb.name
      "*.projects.staging.zitadel.io" = google_certificate_manager_certificate_map.lb.name
    }
    error_message = "The load balancer has a certificate for the environment's hostname and for its projects'."
  }

  assert {
    condition     = google_certificate_manager_dns_authorization.own["staging-projects"].domain == "projects.staging.zitadel.io"
    error_message = "A wildcard is proven by the domain it stands under."
  }

  assert {
    condition     = alltrue([for service in google_compute_backend_service.service : contains(service.custom_response_headers, "X-Robots-Tag: noindex")])
    error_message = "Staging stays out of search results."
  }
}

run "production" {
  variables {
    env = "production"
  }

  assert {
    condition     = one(google_compute_url_map.https.host_rule).hosts == toset(["preview.zitadel.com", "preview.zitadel.com:443"])
    error_message = "vercel.json's routes are for the environment's own hostname only."
  }

  assert {
    condition     = [for entry in google_certificate_manager_certificate_map_entry.own : entry.hostname] == ["preview.zitadel.com"]
    error_message = "Without a projects_domain there is no wildcard certificate."
  }

  assert {
    condition     = keys(output.dns_records) == ["preview.zitadel.com"]
    error_message = "The output names the records of each hostname."
  }

  assert {
    condition     = !anytrue([for service in google_compute_backend_service.service : contains(service.custom_response_headers, "X-Robots-Tag: noindex")])
    error_message = "Search engines may index production."
  }
}
