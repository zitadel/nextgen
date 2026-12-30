# What bringing an environment up needs. None of it is secret.

# The load balancer's address (CLOUD_PRODUCTION_ADDRESS until production's
# domain points at it).
output "address" {
  value = google_compute_global_address.lb.address
}

# What the DNS zones need, made by hand (README.md): each name's certificate
# record first, and its A record when it should point here.
output "dns_records" {
  value = {
    for key, name in local.certificates : name.hostname => {
      certificate = google_certificate_manager_dns_authorization.own[key].dns_resource_record[0]
      address     = { name = "${name.hostname}.", type = "A", data = google_compute_global_address.lb.address }
    }
  }
}

output "sql_connection_name" {
  value = google_sql_database_instance.main.connection_name
}
