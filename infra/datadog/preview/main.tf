# Datadog for the preview environment: the AWS integration of the
# nextgen-preview account and the database monitors. Cluster ids come from
# the aws/preview root's state.

terraform {
  required_version = ">= 1.10"

  backend "s3" {
    bucket       = "nextgen-preview-tofu-state"
    key          = "datadog/preview.tfstate"
    region       = "eu-central-1"
    encrypt      = true
    use_lockfile = true
  }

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

provider "aws" {
  region              = "eu-central-1"
  allowed_account_ids = [var.account_id]
}

# DD_API_KEY, DD_APP_KEY and DD_HOST come from the environment.
provider "datadog" {}

data "terraform_remote_state" "aws" {
  backend = "s3"
  config = {
    bucket = "nextgen-preview-tofu-state"
    key    = "aws/preview.tfstate"
    region = "eu-central-1"
  }
}

locals {
  clusters = data.terraform_remote_state.aws.outputs.cluster_ids
}

module "aws_integration" {
  source         = "../modules/aws-integration"
  aws_account_id = var.account_id
  environment    = "preview"
}

module "monitors" {
  source              = "../modules/aurora-monitors"
  environment         = "preview"
  cluster_ids         = values(local.clusters)
  cp_copy_cluster_ids = [local.clusters.cp_use1]
  notify              = var.notify
}

module "catalog" {
  source           = "../modules/aurora-catalog"
  environment      = "preview"
  cp_cluster_ids   = [local.clusters.cp_euc1, local.clusters.cp_use1]
  cell_cluster_ids = { eu1 = local.clusters.eu1, us1 = local.clusters.us1 }
  stage            = "development"
}

variable "account_id" {
  type = string
}

variable "notify" {
  description = "Notification handle for preview (a Slack channel, not a page)."
  type        = string
}

# Declared so every root takes the same TF_VAR_ set in CI.
variable "vercel_egress_cidrs" {
  type    = list(string)
  default = []
}
