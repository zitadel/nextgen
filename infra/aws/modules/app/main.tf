# The hosted cloud's app in one account, beside the databases of
# modules/environment: one region per cell (modules/app-region), the zone of
# its host, the app secret, the role the deploy workflow assumes and the
# parameter that tells the workflow where everything is.
#
# Phase one runs the server only, the console built into its image: eu1 in
# eu-central-1 (with the control plane, the lead) and us1 in us-east-1. See
# infra/README.md for the order of the first applies.

terraform {
  required_providers {
    aws = {
      source                = "hashicorp/aws"
      version               = "~> 6.0"
      configuration_aliases = [aws.euc1, aws.use1]
    }
  }
}

data "aws_caller_identity" "this" {
  provider = aws.euc1
}

locals {
  prefix = "nextgen-${var.name}"
  tags   = merge(var.tags, { "nextgen:environment" = var.environment, "nextgen:app" = var.name, "managed-by" = "opentofu" })
  hosts  = { eu1 = "eu1.${var.domain}", us1 = "us1.${var.domain}" }
}

# --- zone -----------------------------------------------------------------------
# A zone of its own, so this root never touches the parent domain's records:
# a person delegates the domain to name_servers once, then sets dns_ready.

resource "aws_route53_zone" "this" {
  provider = aws.euc1
  name     = var.domain
  comment  = "nextgen ${var.name}"
  tags     = local.tags
}

# --- the app secret ---------------------------------------------------------------
# One JSON document of the variables the tasks read as secrets (master key,
# hop secret, database URLs, bootstrap admin, Datadog key; the keys are listed
# in the task definition template). A person writes the value; it is never in
# state. Replicated to us-east-1, so each region's tasks read it locally.
# Outside the nextgen-<environment>/ prefix, which the plan role may read.

resource "aws_secretsmanager_secret" "app" {
  provider                = aws.euc1
  name                    = "${local.prefix}/app"
  description             = "The ${var.name} tasks' secret environment, one JSON object; written by a person."
  recovery_window_in_days = 7
  tags                    = local.tags

  replica {
    region = "us-east-1"
  }
}

locals {
  app_secret_arns = {
    euc1 = aws_secretsmanager_secret.app.arn
    use1 = replace(aws_secretsmanager_secret.app.arn, ":eu-central-1:", ":us-east-1:")
  }
  nat_cidrs = [for ip in concat(module.eu1.nat_addresses, module.us1.nat_addresses) : "${ip}/32"]
}

# --- regions ------------------------------------------------------------------------

module "eu1" {
  source                          = "../app-region"
  providers                       = { aws = aws.euc1 }
  name                            = "${local.prefix}-eu1"
  cell                            = "eu1"
  network                         = var.networks["euc1"]
  database_security_group_ids     = var.database_security_group_ids["euc1"]
  control_plane_security_group_id = var.control_plane_security_group_ids["euc1"]
  app_secret_arn                  = local.app_secret_arns["euc1"]
  zone_id                         = aws_route53_zone.this.zone_id
  domain                          = var.domain
  cell_host                       = local.hosts["eu1"]
  dns_ready                       = var.dns_ready
  running                         = var.running
  allowed_cidrs                   = var.allowed_cidrs
  nat_cidrs                       = local.nat_cidrs
  tags                            = local.tags
}

module "us1" {
  source                          = "../app-region"
  providers                       = { aws = aws.use1 }
  name                            = "${local.prefix}-us1"
  cell                            = "us1"
  network                         = var.networks["use1"]
  database_security_group_ids     = var.database_security_group_ids["use1"]
  control_plane_security_group_id = var.control_plane_security_group_ids["use1"]
  app_secret_arn                  = local.app_secret_arns["use1"]
  zone_id                         = aws_route53_zone.this.zone_id
  domain                          = var.domain
  cell_host                       = local.hosts["us1"]
  dns_ready                       = var.dns_ready
  running                         = var.running
  allowed_cidrs                   = var.allowed_cidrs
  nat_cidrs                       = local.nat_cidrs
  tags                            = local.tags
}

# --- logs to Datadog -------------------------------------------------------------------
# The server sends its spans, metrics and logs to the Datadog Agent beside it
# (OTLP). What the container prints (the launcher before the server starts,
# a crash) lands in CloudWatch and goes the databases' way to Datadog.

module "logs_euc1" {
  source          = "../log-forwarder"
  providers       = { aws = aws.euc1 }
  name            = "${local.prefix}-euc1-logs"
  log_group_names = [module.eu1.log_group_name]
  datadog_tags    = { env = var.name }
  tags            = local.tags
}

module "logs_use1" {
  source          = "../log-forwarder"
  providers       = { aws = aws.use1 }
  name            = "${local.prefix}-use1-logs"
  log_group_names = [module.us1.log_group_name]
  datadog_tags    = { env = var.name }
  tags            = local.tags
}

# --- the deploy role ------------------------------------------------------------------------
# Assumed by the deploy workflow, only in its GitHub environment. It pushes
# images, registers task definitions, runs the migrate and seed tasks and
# rolls the services; it cannot read the app secret or change infrastructure.

data "aws_iam_openid_connect_provider" "github" {
  provider = aws.euc1
  url      = "https://token.actions.githubusercontent.com"
}

data "aws_iam_policy_document" "deploy_trust" {
  provider = aws.euc1
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [data.aws_iam_openid_connect_provider.github.arn]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:${var.github_repository}:environment:${var.github_environment}"]
    }
  }
}

resource "aws_iam_role" "deploy" {
  provider             = aws.euc1
  name                 = "${local.prefix}-deploy"
  assume_role_policy   = data.aws_iam_policy_document.deploy_trust.json
  max_session_duration = 3600
  tags                 = local.tags
}

locals {
  account  = data.aws_caller_identity.this.account_id
  families = ["${local.prefix}-eu1", "${local.prefix}-us1"]
}

data "aws_iam_policy_document" "deploy" {
  provider = aws.euc1

  statement {
    sid       = "EcrLogin"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }

  statement {
    sid = "EcrPush"
    actions = [
      "ecr:BatchCheckLayerAvailability",
      "ecr:BatchGetImage",
      "ecr:CompleteLayerUpload",
      "ecr:DescribeImages",
      "ecr:GetDownloadUrlForLayer",
      "ecr:InitiateLayerUpload",
      "ecr:PutImage",
      "ecr:UploadLayerPart",
    ]
    resources = [module.eu1.repository_arn, module.us1.repository_arn]
  }

  # Registering and describing task definitions takes no resource ARN.
  statement {
    sid       = "TaskDefinitions"
    actions   = ["ecs:RegisterTaskDefinition", "ecs:DescribeTaskDefinition", "ecs:ListTaskDefinitions"]
    resources = ["*"]
  }

  statement {
    sid     = "RunTasks"
    actions = ["ecs:RunTask"]
    resources = flatten([for f in local.families : [
      "arn:aws:ecs:*:${local.account}:task-definition/${f}:*",
    ]])
    condition {
      test     = "ArnEquals"
      variable = "ecs:cluster"
      values   = [module.eu1.cluster_arn, module.us1.cluster_arn]
    }
  }

  statement {
    sid     = "TasksAndServices"
    actions = ["ecs:DescribeTasks", "ecs:StopTask", "ecs:UpdateService", "ecs:DescribeServices"]
    resources = flatten([for c in ["eu1", "us1"] : [
      "arn:aws:ecs:*:${local.account}:task/${local.prefix}-${c}/*",
      "arn:aws:ecs:*:${local.account}:service/${local.prefix}-${c}/${c}",
    ]])
  }

  statement {
    sid       = "PassTaskRoles"
    actions   = ["iam:PassRole"]
    resources = concat(module.eu1.role_arns, module.us1.role_arns)
    condition {
      test     = "StringEquals"
      variable = "iam:PassedToService"
      values   = ["ecs-tasks.amazonaws.com"]
    }
  }

  statement {
    sid       = "DeployConfig"
    actions   = ["ssm:GetParameter"]
    resources = [aws_ssm_parameter.deploy.arn]
  }

  statement {
    sid       = "Releases"
    actions   = ["s3:GetObject", "s3:PutObject"]
    resources = ["${aws_s3_bucket.releases.arn}/*"]
  }

  statement {
    sid       = "ReleasesList"
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.releases.arn]
  }
}

resource "aws_iam_role_policy" "deploy" {
  provider = aws.euc1
  name     = "deploy"
  role     = aws_iam_role.deploy.name
  policy   = data.aws_iam_policy_document.deploy.json
}

# --- releases ----------------------------------------------------------------------------------
# One manifest per deployed commit (image digests, the commit), so a release
# can be deployed again, here or after promotion, without a rebuild.

resource "aws_s3_bucket" "releases" {
  provider      = aws.euc1
  bucket_prefix = "${local.prefix}-releases-"
  tags          = local.tags
}

resource "aws_s3_bucket_public_access_block" "releases" {
  provider                = aws.euc1
  bucket                  = aws_s3_bucket.releases.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_versioning" "releases" {
  provider = aws.euc1
  bucket   = aws_s3_bucket.releases.id
  versioning_configuration {
    status = "Enabled"
  }
}

# --- deploy config ------------------------------------------------------------------------------
# Everything the deploy workflow needs, in one parameter it reads at the
# start: no account id or ARN appears in the public workflow files or logs.

resource "aws_ssm_parameter" "deploy" {
  provider = aws.euc1
  name     = "/nextgen/${var.name}/deploy"
  type     = "String"
  tier     = "Standard"
  tags     = local.tags
  value = jsonencode({
    name     = var.name
    domain   = var.domain
    lead     = "eu1"
    releases = aws_s3_bucket.releases.bucket
    cells = {
      eu1 = module.eu1.deploy
      us1 = module.us1.deploy
    }
  })
}
