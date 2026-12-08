# Datadog for the production environment: the AWS integration of the
# nextgen-prod account and the database monitors. Cluster ids come from
# the aws/prod root's state.

terraform {
  required_version = ">= 1.10"

  backend "s3" {
    bucket       = "nextgen-prod-tofu-state"
    key          = "datadog/prod.tfstate"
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
    bucket = "nextgen-prod-tofu-state"
    key    = "aws/prod.tfstate"
    region = "eu-central-1"
  }
}

locals {
  clusters = data.terraform_remote_state.aws.outputs.cluster_ids
}

module "aws_integration" {
  source         = "../modules/aws-integration"
  aws_account_id = var.account_id
  environment    = "prod"
}

module "monitors" {
  source              = "../modules/aurora-monitors"
  environment         = "prod"
  cluster_ids         = values(local.clusters)
  cp_copy_cluster_ids = [local.clusters.cp_use1]
  notify              = var.notify
}

module "catalog" {
  source           = "../modules/aurora-catalog"
  environment      = "prod"
  cp_cluster_ids   = [local.clusters.cp_euc1, local.clusters.cp_use1]
  cell_cluster_ids = { eu1 = local.clusters.eu1, us1 = local.clusters.us1 }
  stage            = "production"
}

variable "account_id" {
  type = string
}

variable "notify" {
  description = "Notification handle for prod (the incident.io pager)."
  type        = string
}

# Declared so every root takes the same TF_VAR_ set in CI.
variable "vercel_egress_cidrs" {
  type    = list(string)
  default = []
}
