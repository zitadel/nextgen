# The preview environment: preview.zitadel.com (Vercel production of main
# today) and branch previews, in the nextgen-preview AWS account. Each branch
# preview gets its own database on these clusters (the launcher creates it).

terraform {
  required_version = ">= 1.10"

  backend "s3" {
    bucket       = "nextgen-preview-tofu-state"
    key          = "aws/preview.tfstate"
    region       = "eu-central-1"
    encrypt      = true
    use_lockfile = true
  }

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.6"
    }
  }
}

provider "aws" {
  alias               = "euc1"
  region              = "eu-central-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = { project = "nextgen", environment = "preview" }
  }
}

provider "aws" {
  alias               = "use1"
  region              = "us-east-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = { project = "nextgen", environment = "preview" }
  }
}

module "env" {
  source          = "../modules/environment"
  providers       = { aws.euc1 = aws.euc1, aws.use1 = aws.use1 }
  environment     = "preview"
  cp_database     = var.cp_database
  allowed_cidrs   = var.vercel_egress_cidrs
  datadog_api_key = var.datadog_api_key
}

variable "account_id" {
  description = "The nextgen-preview account; the provider refuses any other."
  type        = string
}

variable "cp_database" {
  type    = string
  default = "zitadel"
}

variable "datadog_api_key" {
  description = "DD_API_KEY of this environment; the log forwarders read it only when created."
  type        = string
  sensitive   = true
  default     = ""
}

variable "vercel_egress_cidrs" {
  description = "Vercel Static IPs of the cloud project (fra1, iad1), from the Vercel dashboard."
  type        = list(string)
}

output "endpoints" {
  value = {
    cp_writer   = module.env.cp_global_writer_endpoint
    cp_readers  = module.env.cp_reader_endpoints
    cell_writer = module.env.cell_writer_endpoints
  }
}

output "cluster_ids" {
  value = module.env.cluster_ids
}
