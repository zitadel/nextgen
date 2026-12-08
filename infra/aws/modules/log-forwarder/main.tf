# Ships CloudWatch Logs groups of one region to Datadog's log intake through
# Amazon Data Firehose: a subscription filter per group feeds one delivery
# stream; what Datadog refuses after the retry window lands in a small S3
# bucket. No Lambda to patch, no agent.
#
# The Datadog API key never enters OpenTofu state, which the read-only plan
# roles can read: this module makes an empty Secrets Manager secret, the
# apply job writes {"api_key": ...} into it after `tofu apply`, and Firehose
# reads it from there (refreshed every 10 minutes).

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

data "aws_region" "this" {}
data "aws_caller_identity" "this" {}

locals {
  region = data.aws_region.this.region
}

resource "aws_s3_bucket" "failed" {
  bucket_prefix = "${var.name}-failed-"
  force_destroy = true
  tags          = var.tags
}

resource "aws_s3_bucket_public_access_block" "failed" {
  bucket                  = aws_s3_bucket.failed.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_lifecycle_configuration" "failed" {
  bucket = aws_s3_bucket.failed.id
  rule {
    id     = "expire"
    status = "Enabled"
    filter {}
    expiration {
      days = 14
    }
  }
}

resource "aws_secretsmanager_secret" "datadog" {
  name                    = "${var.name}/datadog-api-key"
  description             = "{\"api_key\": \"<Datadog API key>\"}, written by the infra workflow's apply job."
  recovery_window_in_days = 0
  tags                    = var.tags
}

resource "aws_iam_role" "firehose" {
  name                 = "${var.name}-firehose"
  permissions_boundary = var.permissions_boundary
  tags                 = var.tags
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "firehose.amazonaws.com" }
      Action    = "sts:AssumeRole"
      Condition = { StringEquals = { "sts:ExternalId" = data.aws_caller_identity.this.account_id } }
    }]
  })
}

resource "aws_iam_role_policy" "firehose" {
  name = "failed-to-s3"
  role = aws_iam_role.firehose.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect   = "Allow"
        Action   = ["s3:AbortMultipartUpload", "s3:GetBucketLocation", "s3:GetObject", "s3:ListBucket", "s3:ListBucketMultipartUploads", "s3:PutObject"]
        Resource = [aws_s3_bucket.failed.arn, "${aws_s3_bucket.failed.arn}/*"]
      },
      {
        Effect   = "Allow"
        Action   = "secretsmanager:GetSecretValue"
        Resource = aws_secretsmanager_secret.datadog.arn
      },
    ]
  })
}

resource "aws_kinesis_firehose_delivery_stream" "this" {
  name        = var.name
  destination = "http_endpoint"
  tags        = var.tags

  http_endpoint_configuration {
    name               = "Datadog"
    url                = var.datadog_logs_url
    role_arn           = aws_iam_role.firehose.arn
    buffering_size     = 2 # MiB, Datadog's recommendation
    buffering_interval = 60
    retry_duration     = 300
    s3_backup_mode     = "FailedDataOnly"

    secrets_manager_configuration {
      enabled    = true
      secret_arn = aws_secretsmanager_secret.datadog.arn
      role_arn   = aws_iam_role.firehose.arn
    }

    s3_configuration {
      role_arn           = aws_iam_role.firehose.arn
      bucket_arn         = aws_s3_bucket.failed.arn
      buffering_size     = 5
      buffering_interval = 300
      compression_format = "GZIP"
    }

    request_configuration {
      content_encoding = "GZIP"
      dynamic "common_attributes" {
        for_each = var.datadog_tags
        content {
          name  = common_attributes.key
          value = common_attributes.value
        }
      }
    }
  }

  depends_on = [aws_iam_role_policy.firehose]
}

# CloudWatch Logs -> Firehose.
resource "aws_iam_role" "subscription" {
  name                 = "${var.name}-cwl"
  permissions_boundary = var.permissions_boundary
  tags                 = var.tags
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "logs.amazonaws.com" }
      Action    = "sts:AssumeRole"
      Condition = { StringLike = { "aws:SourceArn" = "arn:aws:logs:${local.region}:${data.aws_caller_identity.this.account_id}:*" } }
    }]
  })
}

resource "aws_iam_role_policy" "subscription" {
  name = "put-to-firehose"
  role = aws_iam_role.subscription.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["firehose:PutRecord", "firehose:PutRecordBatch"]
      Resource = aws_kinesis_firehose_delivery_stream.this.arn
    }]
  })
}

resource "aws_cloudwatch_log_subscription_filter" "this" {
  for_each        = toset(var.log_group_names)
  name            = "datadog"
  log_group_name  = each.value
  filter_pattern  = ""
  destination_arn = aws_kinesis_firehose_delivery_stream.this.arn
  role_arn        = aws_iam_role.subscription.arn

  depends_on = [aws_iam_role_policy.subscription]
}
