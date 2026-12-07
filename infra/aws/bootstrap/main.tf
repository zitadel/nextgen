# Run once per account (Cloud-Preview, Cloud-Production) by a person with admin
# access to that account. It creates what CI needs to run the other roots:
# the state bucket and two GitHub OIDC roles. See infra/README.md.
#
#   tofu -chdir=infra/aws/bootstrap init
#   tofu -chdir=infra/aws/bootstrap apply -var environment=preview -var account_id=<id>
#
# Its own state starts local; after the first apply, uncomment the backend
# below and run `tofu init -migrate-state` so it lives in the bucket it made.

terraform {
  required_version = ">= 1.10"

  # backend "s3" {
  #   bucket       = "nextgen-<environment>-tofu-state"
  #   key          = "aws/bootstrap.tfstate"
  #   region       = "eu-central-1"
  #   encrypt      = true
  #   use_lockfile = true
  # }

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
    tags = { project = "nextgen", environment = var.environment, managed-by = "opentofu" }
  }
}

variable "environment" {
  description = "preview or prod."
  type        = string
  validation {
    condition     = contains(["preview", "prod"], var.environment)
    error_message = "environment must be preview or prod."
  }
}

variable "account_id" {
  type = string
}

variable "github_repository" {
  type    = string
  default = "zitadel/nextgen"
}

locals {
  name = "nextgen-${var.environment}"
  # Who may assume each role. Plans run for pull requests from branches of
  # this repository (forks get no OIDC token). Applies run only from main in
  # the GitHub environment that matches this account, which has required
  # reviewers.
  plan_subjects = [
    "repo:${var.github_repository}:pull_request",
    "repo:${var.github_repository}:ref:refs/heads/main",
  ]
  apply_subjects = ["repo:${var.github_repository}:environment:infra-${var.environment}"]
}

# --- state -------------------------------------------------------------------

resource "aws_s3_bucket" "state" {
  bucket = "${local.name}-tofu-state"
  lifecycle {
    prevent_destroy = true
  }
}

resource "aws_s3_bucket_versioning" "state" {
  bucket = aws_s3_bucket.state.id
  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "state" {
  bucket = aws_s3_bucket.state.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "aws:kms"
    }
  }
}

resource "aws_s3_bucket_public_access_block" "state" {
  bucket                  = aws_s3_bucket.state.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# --- GitHub OIDC ---------------------------------------------------------------

resource "aws_iam_openid_connect_provider" "github" {
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
}

data "aws_iam_policy_document" "trust" {
  for_each = { plan = local.plan_subjects, apply = local.apply_subjects }
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = [aws_iam_openid_connect_provider.github.arn]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = each.value
    }
  }
}

resource "aws_iam_role" "plan" {
  name                 = "${local.name}-tofu-plan"
  assume_role_policy   = data.aws_iam_policy_document.trust["plan"].json
  max_session_duration = 3600
}

# Plan reads everything and the state; it never writes outside the lock file.
resource "aws_iam_role_policy_attachment" "plan_read" {
  role       = aws_iam_role.plan.name
  policy_arn = "arn:aws:iam::aws:policy/ReadOnlyAccess"
}

data "aws_iam_policy_document" "plan_state" {
  statement {
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.state.arn]
  }
  statement {
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.state.arn}/*"]
  }
  statement {
    actions   = ["s3:PutObject", "s3:DeleteObject"]
    resources = ["${aws_s3_bucket.state.arn}/*.tflock"]
  }
  # random_password values and secret versions are read during refresh.
  statement {
    actions   = ["secretsmanager:GetSecretValue"]
    resources = ["arn:aws:secretsmanager:*:${var.account_id}:secret:${local.name}/*"]
  }
}

resource "aws_iam_role_policy" "plan_state" {
  name   = "tofu-state"
  role   = aws_iam_role.plan.name
  policy = data.aws_iam_policy_document.plan_state.json
}

resource "aws_iam_role" "apply" {
  name                 = "${local.name}-tofu-apply"
  assume_role_policy   = data.aws_iam_policy_document.trust["apply"].json
  max_session_duration = 3600
}

# Broad on purpose for now; the SCPs on the account (region allowlist, no
# disabling CloudTrail, no deleting clusters in prod) are the outer fence.
resource "aws_iam_role_policy_attachment" "apply_admin" {
  role       = aws_iam_role.apply.name
  policy_arn = "arn:aws:iam::aws:policy/AdministratorAccess"
}

output "plan_role_arn" {
  value = aws_iam_role.plan.arn
}

output "apply_role_arn" {
  value = aws_iam_role.apply.arn
}

output "state_bucket" {
  value = aws_s3_bucket.state.bucket
}
