# Lets Datadog read one AWS account's CloudWatch metrics, RDS events and
# resource configuration (for Cloud Cost): an IAM role Datadog assumes (with an external id Datadog issues) and the
# account registration on the Datadog side. Apply once per account, with the
# aws provider pointed at that account.

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    datadog = {
      source  = "DataDog/datadog"
      version = "~> 3.60"
    }
  }
}

resource "datadog_integration_aws_external_id" "this" {}

data "aws_iam_policy_document" "trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "AWS"
      identifiers = ["arn:aws:iam::${var.datadog_aws_account_id}:root"]
    }
    condition {
      test     = "StringEquals"
      variable = "sts:ExternalId"
      values   = [datadog_integration_aws_external_id.this.id]
    }
  }
}

resource "aws_iam_role" "datadog" {
  name               = "DatadogIntegrationRole"
  assume_role_policy = data.aws_iam_policy_document.trust.json
}

# The read-only permissions Datadog documents for the integration, trimmed to
# what the databases need.
data "aws_iam_policy_document" "read" {
  statement {
    actions = [
      "cloudwatch:Get*",
      "cloudwatch:List*",
      "cloudwatch:Describe*",
      "rds:Describe*",
      "rds:List*",
      "tag:GetResources",
      "tag:GetTagKeys",
      "tag:GetTagValues",
      "ec2:Describe*",
      "events:Describe*",
      "events:List*",
      "logs:Describe*",
      "logs:Get*",
      "logs:FilterLogEvents",
    ]
    resources = ["*"]
  }
}

resource "aws_iam_role_policy" "read" {
  role   = aws_iam_role.datadog.name
  policy = data.aws_iam_policy_document.read.json
}

# Resource collection (resources_config.extended_collection, on by default):
# Datadog reads resource configuration with AWS's managed SecurityAudit
# policy. Cloud Cost needs it to tie costs to resources and to make its
# recommendations.
resource "aws_iam_role_policy_attachment" "security_audit" {
  role       = aws_iam_role.datadog.name
  policy_arn = "arn:aws:iam::aws:policy/SecurityAudit"
}

resource "datadog_integration_aws_account" "this" {
  aws_account_id = var.aws_account_id
  aws_partition  = "aws"
  account_tags   = ["env:${var.environment}", "project:nextgen"]

  aws_regions {
    include_only = var.regions
  }

  auth_config {
    aws_auth_config_role {
      role_name   = aws_iam_role.datadog.name
      external_id = datadog_integration_aws_external_id.this.id
    }
  }

  metrics_config {
    namespace_filters {
      include_only = ["AWS/RDS"]
    }
  }

  logs_config {
    lambda_forwarder {}
  }

  resources_config {}

  traces_config {
    xray_services {}
  }
}
