output "name_servers" {
  description = "Delegate the domain to these in its parent zone, then set dns_ready."
  value       = aws_route53_zone.this.name_servers
}

output "nat_addresses" {
  description = "The outbound addresses per region: the list customers allowlist."
  value = {
    euc1 = module.eu1.nat_addresses
    use1 = module.us1.nat_addresses
  }
}

output "deploy_role_arn" {
  description = "The GitHub environment's AWS_DEPLOY_ROLE_ARN secret."
  value       = aws_iam_role.deploy.arn
}

output "app_secret_name" {
  value = aws_secretsmanager_secret.app.name
}

output "deploy_parameter" {
  value = aws_ssm_parameter.deploy.name
}

output "datadog_secret_arns" {
  description = "Secrets the apply job fills with the Datadog API key."
  value       = [module.logs_euc1.datadog_secret_arn, module.logs_use1.datadog_secret_arn]
}
