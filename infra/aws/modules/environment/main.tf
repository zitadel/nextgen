# One nextgen environment (preview or prod) in its own AWS account:
#
# - the control plane (cp): an Aurora global database, writer in Frankfurt,
#   a read-only copy in us-east-1 that the us1 cell reads platform data from;
# - one Aurora cluster per cell: eu1 in Frankfurt, us1 in us-east-1.
#
# Regional resilience (readers in a second AZ, in-residency secondaries such
# as eu1 -> Ireland, the ap1 cell) is added by raising instance counts and
# adding module calls; see infra/README.md.

terraform {
  required_providers {
    aws = {
      source                = "hashicorp/aws"
      version               = "~> 6.0"
      configuration_aliases = [aws.euc1, aws.use1]
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.6"
    }
  }
}

locals {
  prefix = "nextgen-${var.environment}"
  tags   = merge(var.tags, { "nextgen:environment" = var.environment, "managed-by" = "opentofu" })
}

module "net_euc1" {
  source    = "../network"
  providers = { aws = aws.euc1 }
  name      = "${local.prefix}-euc1"
  cidr      = "10.10.0.0/16"
  tags      = local.tags
}

module "net_use1" {
  source    = "../network"
  providers = { aws = aws.use1 }
  name      = "${local.prefix}-use1"
  cidr      = "10.20.0.0/16"
  tags      = local.tags
}

# Master passwords live in state (encrypted S3, see bootstrap) and in Secrets
# Manager for people; the app uses its own roles, created by migrations.
resource "random_password" "master" {
  for_each         = toset(["cp", "eu1", "us1"])
  length           = 40
  special          = true
  override_special = "-_.~"
}

resource "aws_secretsmanager_secret" "master" {
  provider = aws.euc1
  for_each = random_password.master
  name     = "${local.prefix}/${each.key}/master"
  tags     = local.tags
}

resource "aws_secretsmanager_secret_version" "master" {
  provider      = aws.euc1
  for_each      = random_password.master
  secret_id     = aws_secretsmanager_secret.master[each.key].id
  secret_string = each.value.result
}

# --- control plane -----------------------------------------------------------

resource "aws_rds_global_cluster" "cp" {
  provider                  = aws.euc1
  global_cluster_identifier = "${local.prefix}-cp"
  engine                    = "aurora-postgresql"
  engine_version            = var.engine_version
  storage_encrypted         = true
  deletion_protection       = true
}

module "cp_euc1" {
  source            = "../aurora"
  providers         = { aws = aws.euc1 }
  name              = "${local.prefix}-cp-euc1"
  role              = "primary"
  global_cluster_id = aws_rds_global_cluster.cp.id
  engine_version    = var.engine_version
  instance_class    = var.instance_class
  instance_count    = var.cp_instance_count
  master_password   = random_password.master["cp"].result
  vpc_id            = module.net_euc1.vpc_id
  subnet_ids        = module.net_euc1.subnet_ids
  allowed_cidrs     = var.allowed_cidrs
  cron_database     = var.cp_database
  tags              = local.tags
}

module "cp_use1" {
  source            = "../aurora"
  providers         = { aws = aws.use1 }
  name              = "${local.prefix}-cp-use1"
  role              = "secondary"
  global_cluster_id = aws_rds_global_cluster.cp.id
  engine_version    = var.engine_version
  instance_class    = var.instance_class
  instance_count    = 1
  vpc_id            = module.net_use1.vpc_id
  subnet_ids        = module.net_use1.subnet_ids
  allowed_cidrs     = var.allowed_cidrs
  cron_database     = var.cp_database
  tags              = local.tags

  depends_on = [module.cp_euc1]
}

# --- cells -------------------------------------------------------------------

module "cell_eu1" {
  source          = "../aurora"
  providers       = { aws = aws.euc1 }
  name            = "${local.prefix}-eu1"
  role            = "regional"
  engine_version  = var.engine_version
  instance_class  = var.instance_class
  instance_count  = var.cell_instance_count
  master_password = random_password.master["eu1"].result
  vpc_id          = module.net_euc1.vpc_id
  subnet_ids      = module.net_euc1.subnet_ids
  allowed_cidrs   = var.allowed_cidrs
  tags            = merge(local.tags, { "nextgen:cell" = "eu1", "nextgen:residency" = "eu" })
}

module "cell_us1" {
  source          = "../aurora"
  providers       = { aws = aws.use1 }
  name            = "${local.prefix}-us1"
  role            = "regional"
  engine_version  = var.engine_version
  instance_class  = var.instance_class
  instance_count  = var.cell_instance_count
  master_password = random_password.master["us1"].result
  vpc_id          = module.net_use1.vpc_id
  subnet_ids      = module.net_use1.subnet_ids
  allowed_cidrs   = var.allowed_cidrs
  tags            = merge(local.tags, { "nextgen:cell" = "us1", "nextgen:residency" = "us" })
}

# --- logs to Datadog -----------------------------------------------------------

module "logs_euc1" {
  source          = "../log-forwarder"
  providers       = { aws = aws.euc1 }
  name            = "${local.prefix}-euc1-logs"
  log_group_names = [module.cp_euc1.log_group_name, module.cell_eu1.log_group_name]
  datadog_api_key = var.datadog_api_key
  datadog_tags    = { env = var.environment }
  tags            = local.tags
}

module "logs_use1" {
  source          = "../log-forwarder"
  providers       = { aws = aws.use1 }
  name            = "${local.prefix}-use1-logs"
  log_group_names = [module.cp_use1.log_group_name, module.cell_us1.log_group_name]
  datadog_api_key = var.datadog_api_key
  datadog_tags    = { env = var.environment }
  tags            = local.tags
}
