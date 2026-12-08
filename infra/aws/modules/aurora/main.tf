# One Aurora PostgreSQL cluster in one region: the primary of a global
# database, a secondary (read-only copy) of one, or a plain regional cluster.
#
# The caller passes the provider for the region. Secondaries take no master
# credentials: they replicate the primary's.

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

locals {
  is_secondary = var.role == "secondary"
  tags         = merge(var.tags, { "nextgen:cluster" = var.name, "nextgen:role" = var.role })
}

data "aws_vpc" "this" {
  id = var.vpc_id
}

resource "aws_kms_key" "this" {
  description             = "nextgen ${var.name} storage"
  deletion_window_in_days = 30
  enable_key_rotation     = true
  tags                    = local.tags
}

resource "aws_db_subnet_group" "this" {
  name       = var.name
  subnet_ids = var.subnet_ids
  tags       = local.tags
}

# Postgres is reachable only from the CIDRs given (Vercel's static egress IPs
# for the regions we run in, later the PrivateLink NLB's subnets).
resource "aws_security_group" "this" {
  name        = "${var.name}-pg"
  description = "Postgres for ${var.name}"
  vpc_id      = data.aws_vpc.this.id
  tags        = local.tags
}

resource "aws_vpc_security_group_ingress_rule" "pg" {
  for_each          = toset(var.allowed_cidrs)
  security_group_id = aws_security_group.this.id
  cidr_ipv4         = each.value
  from_port         = 5432
  to_port           = 5432
  ip_protocol       = "tcp"
  description       = "Postgres from ${each.value}"
}

resource "aws_rds_cluster_parameter_group" "this" {
  name   = var.name
  family = "aurora-postgresql${split(".", var.engine_version)[0]}"
  tags   = local.tags

  parameter {
    name  = "rds.force_ssl"
    value = "1"
  }
  parameter {
    name         = "shared_preload_libraries"
    value        = "pg_stat_statements,pg_cron"
    apply_method = "pending-reboot"
  }
  # pg_cron runs its jobs in one database. The control plane's heartbeat
  # (zitadel_nextgen.cell_platform_heartbeat) is scheduled there.
  dynamic "parameter" {
    for_each = var.cron_database == null ? [] : [var.cron_database]
    content {
      name         = "cron.database_name"
      value        = parameter.value
      apply_method = "pending-reboot"
    }
  }
}

# Aurora writes the Postgres log here (enabled_cloudwatch_logs_exports). Made
# by OpenTofu so it has a retention and exists before a subscription filter
# ships it to Datadog; RDS would otherwise create it without retention.
resource "aws_cloudwatch_log_group" "postgresql" {
  name              = "/aws/rds/cluster/${var.name}/postgresql"
  retention_in_days = var.log_retention_days
  tags              = local.tags
}

resource "aws_rds_cluster" "this" {
  cluster_identifier              = var.name
  engine                          = "aurora-postgresql"
  engine_version                  = var.engine_version
  global_cluster_identifier       = var.global_cluster_id
  db_subnet_group_name            = aws_db_subnet_group.this.name
  vpc_security_group_ids          = [aws_security_group.this.id]
  db_cluster_parameter_group_name = aws_rds_cluster_parameter_group.this.name
  storage_encrypted               = true
  kms_key_id                      = aws_kms_key.this.arn
  backup_retention_period         = var.backup_retention_days
  preferred_backup_window         = "02:00-03:00"
  copy_tags_to_snapshot           = true
  deletion_protection             = true
  skip_final_snapshot             = false
  final_snapshot_identifier       = "${var.name}-final"
  enabled_cloudwatch_logs_exports = ["postgresql"]

  master_username = local.is_secondary ? null : "postgres"
  master_password = local.is_secondary ? null : var.master_password

  tags = local.tags

  depends_on = [aws_cloudwatch_log_group.postgresql]

  lifecycle {
    prevent_destroy = true
    # A switchover or failover moves the writer between the global database's
    # clusters. That is an operation (see the runbook), not a config change.
    ignore_changes = [global_cluster_identifier, replication_source_identifier]
  }
}

resource "aws_rds_cluster_instance" "this" {
  count                                 = var.instance_count
  identifier                            = "${var.name}-${count.index}"
  cluster_identifier                    = aws_rds_cluster.this.id
  engine                                = aws_rds_cluster.this.engine
  engine_version                        = aws_rds_cluster.this.engine_version
  instance_class                        = var.instance_class
  db_subnet_group_name                  = aws_db_subnet_group.this.name
  publicly_accessible                   = var.publicly_accessible
  performance_insights_enabled          = true
  performance_insights_kms_key_id       = aws_kms_key.this.arn
  performance_insights_retention_period = 7
  monitoring_interval                   = var.enhanced_monitoring_role_arn == null ? 0 : 15
  monitoring_role_arn                   = var.enhanced_monitoring_role_arn
  auto_minor_version_upgrade            = false
  tags                                  = local.tags
}
