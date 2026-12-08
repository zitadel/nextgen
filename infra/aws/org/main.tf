# The AWS Organization itself, in the management account: one organization
# CloudTrail trail (management events, every account, every region), kept in
# S3 for a year and shipped to Datadog through CloudWatch Logs and Firehose.
# Team access to the member accounts (IAM Identity Center) is in access.tf.
#
# Applied by CI in the infra-org GitHub environment, with a role that can
# only touch what this root manages (made by bootstrap.sh next to this file,
# not by aws/bootstrap). Member accounts cannot change or stop an
# organization trail.

terraform {
  required_version = ">= 1.10"

  backend "s3" {
    bucket       = "nextgen-org-tofu-state"
    key          = "aws/org.tfstate"
    region       = "eu-central-1"
    encrypt      = true
    use_lockfile = true
  }

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

provider "aws" {
  region              = "eu-central-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = { project = "nextgen", environment = "org", managed-by = "opentofu" }
  }
}

variable "account_id" {
  description = "The management account; the provider refuses any other."
  type        = string
}

# Declared so every AWS root takes the same TF_ variables in CI.
variable "vercel_egress_cidrs" {
  type    = list(string)
  default = []
}

data "aws_organizations_organization" "this" {}

# boundary is made by bootstrap.sh. The apply role may only create or change
# roles that carry it, so no role made here can hold more than it allows.
locals {
  name      = "nextgen-org"
  trail     = "${local.name}-trail"
  trail_arn = "arn:aws:cloudtrail:eu-central-1:${var.account_id}:trail/${local.trail}"
  tags      = { "nextgen:environment" = "org" }
  boundary  = "arn:aws:iam::${var.account_id}:policy/${local.name}-boundary"
}

# --- S3: the durable copy ------------------------------------------------------

resource "aws_s3_bucket" "trail" {
  bucket_prefix = "${local.name}-cloudtrail-"
  tags          = local.tags
  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_s3_bucket_versioning" "trail" {
  bucket = aws_s3_bucket.trail.id
  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_public_access_block" "trail" {
  bucket                  = aws_s3_bucket.trail.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_lifecycle_configuration" "trail" {
  bucket = aws_s3_bucket.trail.id
  rule {
    id     = "expire"
    status = "Enabled"
    filter {}
    expiration {
      days = 365
    }
    noncurrent_version_expiration {
      noncurrent_days = 30
    }
  }
}

resource "aws_s3_bucket_policy" "trail" {
  bucket = aws_s3_bucket.trail.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid       = "AclCheck"
        Effect    = "Allow"
        Principal = { Service = "cloudtrail.amazonaws.com" }
        Action    = "s3:GetBucketAcl"
        Resource  = aws_s3_bucket.trail.arn
        Condition = { StringEquals = { "aws:SourceArn" = local.trail_arn } }
      },
      {
        Sid       = "WriteManagementAccount"
        Effect    = "Allow"
        Principal = { Service = "cloudtrail.amazonaws.com" }
        Action    = "s3:PutObject"
        Resource  = "${aws_s3_bucket.trail.arn}/AWSLogs/${var.account_id}/*"
        Condition = { StringEquals = { "s3:x-amz-acl" = "bucket-owner-full-control", "aws:SourceArn" = local.trail_arn } }
      },
      {
        Sid       = "WriteOrganization"
        Effect    = "Allow"
        Principal = { Service = "cloudtrail.amazonaws.com" }
        Action    = "s3:PutObject"
        Resource  = "${aws_s3_bucket.trail.arn}/AWSLogs/${data.aws_organizations_organization.this.id}/*"
        Condition = { StringEquals = { "s3:x-amz-acl" = "bucket-owner-full-control", "aws:SourceArn" = local.trail_arn } }
      },
    ]
  })
}

# --- CloudWatch Logs: the copy that goes to Datadog ----------------------------

resource "aws_cloudwatch_log_group" "trail" {
  name              = "/aws/cloudtrail/${local.name}"
  retention_in_days = 30
  tags              = local.tags
}

resource "aws_iam_role" "trail_to_logs" {
  name                 = "${local.name}-cloudtrail-logs"
  permissions_boundary = local.boundary
  tags                 = local.tags
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "cloudtrail.amazonaws.com" }
      Action    = "sts:AssumeRole"
      Condition = { StringEquals = { "aws:SourceArn" = local.trail_arn } }
    }]
  })
}

resource "aws_iam_role_policy" "trail_to_logs" {
  name = "write-log-group"
  role = aws_iam_role.trail_to_logs.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
      Resource = "${aws_cloudwatch_log_group.trail.arn}:*"
    }]
  })
}

# --- the trail -------------------------------------------------------------------

resource "aws_cloudtrail" "org" {
  name                          = local.trail
  s3_bucket_name                = aws_s3_bucket.trail.id
  is_organization_trail         = true
  is_multi_region_trail         = true
  include_global_service_events = true
  enable_log_file_validation    = true
  cloud_watch_logs_group_arn    = "${aws_cloudwatch_log_group.trail.arn}:*"
  cloud_watch_logs_role_arn     = aws_iam_role.trail_to_logs.arn
  tags                          = local.tags

  depends_on = [aws_s3_bucket_policy.trail, aws_iam_role_policy.trail_to_logs]
}

module "logs" {
  source               = "../modules/log-forwarder"
  name                 = "${local.name}-logs"
  log_group_names      = [aws_cloudwatch_log_group.trail.name]
  datadog_tags         = { env = "org" }
  permissions_boundary = local.boundary
  tags                 = local.tags
}

output "trail_bucket" {
  value = aws_s3_bucket.trail.bucket
}

output "datadog_secret_arns" {
  description = "The apply job writes the Datadog API key into these."
  value       = [module.logs.datadog_secret_arn]
}
