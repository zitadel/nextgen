# The hosts the Vercel env vars point at (CLOUD_DATABASE_URL,
# CLOUD_<CELL>_DATABASE_URL, CLOUD_<CELL>_PLATFORM_DSN,
# NEXTGEN_CELL_PLATFORM_PRIMARY_DSN). Hosts only; credentials stay in
# Secrets Manager.

output "cp_global_writer_endpoint" {
  description = "Follows the writer across a switchover: what the cp and NEXTGEN_CELL_PLATFORM_PRIMARY_DSN use."
  value       = aws_rds_global_cluster.cp.endpoint
}

output "cp_reader_endpoints" {
  description = "The cp copy each cell reads (CLOUD_<CELL>_PLATFORM_DSN)."
  value = {
    eu1 = module.cp_euc1.reader_endpoint
    us1 = module.cp_use1.reader_endpoint
  }
}

output "cell_writer_endpoints" {
  value = {
    eu1 = module.cell_eu1.writer_endpoint
    us1 = module.cell_us1.writer_endpoint
  }
}

output "cluster_ids" {
  description = "For the Datadog monitors."
  value = {
    cp_euc1 = module.cp_euc1.cluster_id
    cp_use1 = module.cp_use1.cluster_id
    eu1     = module.cell_eu1.cluster_id
    us1     = module.cell_us1.cluster_id
  }
}

output "datadog_secret_arns" {
  description = "Secrets the apply job fills with the Datadog API key."
  value       = [module.logs_euc1.datadog_secret_arn, module.logs_use1.datadog_secret_arn]
}

output "networks" {
  description = "The VPC per region, for what runs beside the databases (modules/app)."
  value = {
    euc1 = {
      vpc_id              = module.net_euc1.vpc_id
      cidr                = module.net_euc1.cidr
      internet_gateway_id = module.net_euc1.internet_gateway_id
    }
    use1 = {
      vpc_id              = module.net_use1.vpc_id
      cidr                = module.net_use1.cidr
      internet_gateway_id = module.net_use1.internet_gateway_id
    }
  }
}

output "control_plane_security_group_ids" {
  description = "The control plane clusters' security groups per region: the other region's tasks reach the global writer there over the internet."
  value = {
    euc1 = module.cp_euc1.security_group_id
    use1 = module.cp_use1.security_group_id
  }
}

output "database_security_group_ids" {
  description = "The clusters' security groups per region, which modules/app opens to its tasks."
  value = {
    euc1 = [module.cp_euc1.security_group_id, module.cell_eu1.security_group_id]
    use1 = [module.cp_use1.security_group_id, module.cell_us1.security_group_id]
  }
}
