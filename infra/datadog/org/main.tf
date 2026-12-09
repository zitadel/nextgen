# Datadog Cloud Cost for the whole AWS organization: the management account
# is registered with Datadog for billing only (AWS/Billing metrics, no
# resource collection), through a role that may read nothing but the CUR 2.0 export
# that aws/org makes, Cost Explorer and the organization's account list.
#
# Applied by CI in the infra-org GitHub environment, with the same scoped
# apply role as aws/org: it may make only nextgen-org-* roles that carry the
# nextgen-org-boundary policy, and that boundary (bootstrap.sh) is what
# allows the reads below.

terraform {
  required_version = ">= 1.10"

  backend "s3" {
    bucket       = "nextgen-org-tofu-state"
    key          = "datadog/org.tfstate"
    region       = "eu-central-1"
    encrypt      = true
    use_lockfile = true
  }

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    # 4.11 added datadog_integration_aws_account_ccm_config, the only
    # resource that registers a CUR 2.0 (Data Exports) report.
    datadog = {
      source  = "DataDog/datadog"
      version = "~> 4.11"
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

# DD_API_KEY, DD_APP_KEY and DD_HOST come from the environment.
provider "datadog" {}

data "terraform_remote_state" "org" {
  backend = "s3"
  config = {
    bucket = "nextgen-org-tofu-state"
    key    = "aws/org.tfstate"
    region = "eu-central-1"
  }
}

locals {
  name     = "nextgen-org"
  boundary = "arn:aws:iam::${var.account_id}:policy/${local.name}-boundary"
  cur      = data.terraform_remote_state.org.outputs.cur
}

resource "datadog_integration_aws_external_id" "this" {}

resource "aws_iam_role" "datadog" {
  name                 = "${local.name}-datadog"
  permissions_boundary = local.boundary
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { AWS = "arn:aws:iam::${var.datadog_aws_account_id}:root" }
      Action    = "sts:AssumeRole"
      Condition = { StringEquals = { "sts:ExternalId" = datadog_integration_aws_external_id.this.id } }
    }]
  })
}

# Datadog's documented Cloud Cost policy, scoped to our export, plus the
# Cost Optimization Hub reads its recommendations use, and the CloudWatch and
# tag reads the integration itself needs for the billing metrics.
resource "aws_iam_role_policy" "cloud_cost" {
  name = "cloud-cost"
  role = aws_iam_role.datadog.name
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid      = "ReadBucket"
        Effect   = "Allow"
        Action   = ["s3:ListBucket", "s3:GetBucketLocation"]
        Resource = "arn:aws:s3:::${local.cur.bucket}"
      },
      {
        Sid      = "GetBill"
        Effect   = "Allow"
        Action   = "s3:GetObject"
        Resource = "arn:aws:s3:::${local.cur.bucket}/${local.cur.prefix}/${local.cur.name}/*"
      },
      {
        Sid    = "CostReads"
        Effect = "Allow"
        Action = [
          "ce:Get*",
          "cur:DescribeReportDefinitions",
          "bcm-data-exports:GetExport",
          "bcm-data-exports:ListExports",
          "organizations:Describe*",
          "organizations:List*",
          "cost-optimization-hub:GetRecommendation",
          "cost-optimization-hub:ListRecommendations",
          "cloudwatch:Get*",
          "cloudwatch:List*",
          "cloudwatch:Describe*",
          "tag:GetResources",
          "tag:GetTagKeys",
          "tag:GetTagValues",
        ]
        Resource = "*"
      },
    ]
  })
}

resource "datadog_integration_aws_account" "this" {
  aws_account_id = var.account_id
  aws_partition  = "aws"
  account_tags   = ["env:org", "project:nextgen"]

  # Billing is global; nothing to poll per region.
  aws_regions {
    include_only = ["us-east-1"]
  }

  auth_config {
    aws_auth_config_role {
      role_name   = aws_iam_role.datadog.name
      external_id = datadog_integration_aws_external_id.this.id
    }
  }

  # Datadog treats an account with nothing collected as disabled and then
  # refuses its CUR config, so it collects the one billing namespace (a few
  # series, us-east-1 only) and nothing else.
  metrics_config {
    enabled                   = true
    automute_enabled          = false
    collect_cloudwatch_alarms = false
    collect_custom_metrics    = false
    namespace_filters {
      include_only = ["AWS/Billing"]
    }
  }

  resources_config {
    extended_collection                          = false
    cloud_security_posture_management_collection = false
  }

  logs_config {
    lambda_forwarder {}
  }

  traces_config {
    xray_services {}
  }

  depends_on = [aws_iam_role_policy.cloud_cost]
}

# The CUR 2.0 export of the organization. Every member account's cost comes
# through it. datadog_aws_cur_config only registers legacy CUR reports
# (Datadog looks them up with cur:DescribeReportDefinitions, where a Data
# Export never appears), so CUR 2.0 goes through the account's CCM config.
resource "datadog_integration_aws_account_ccm_config" "this" {
  aws_account_config_id = datadog_integration_aws_account.this.id

  ccm_config {
    data_export_configs {
      report_type   = "CUR2.0"
      report_name   = local.cur.name
      report_prefix = local.cur.prefix
      bucket_name   = local.cur.bucket
      bucket_region = local.cur.region
    }
  }
}

variable "account_id" {
  description = "The management account; the provider refuses any other."
  type        = string
}

variable "datadog_aws_account_id" {
  description = "The AWS account Datadog assumes roles from (Datadog docs, AWS integration, for our Datadog site)."
  type        = string
  default     = "464622532012"
}

# Declared so every root takes the same TF_VAR_ set in CI.
variable "vercel_egress_cidrs" {
  type    = list(string)
  default = []
}
