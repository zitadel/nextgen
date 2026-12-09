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
  source        = "../modules/environment"
  providers     = { aws.euc1 = aws.euc1, aws.use1 = aws.use1 }
  environment   = "preview"
  cp_database   = var.cp_database
  allowed_cidrs = var.vercel_egress_cidrs
}

# AWS staging (phase one of moving the cloud to AWS): the server with the
# console built in, one ECS service per cell, beside these databases, with
# databases of its own on the same clusters. Off until its domain is set; see
# infra/README.md ("AWS staging") for the order of the first applies.
module "staging" {
  count                            = var.staging == null ? 0 : 1
  source                           = "../modules/app"
  providers                        = { aws.euc1 = aws.euc1, aws.use1 = aws.use1 }
  name                             = "staging"
  environment                      = "preview"
  domain                           = try(var.staging.domain, "")
  dns_ready                        = try(var.staging.dns_ready, false)
  running                          = try(var.staging.running, false)
  networks                         = module.env.networks
  database_security_group_ids      = module.env.database_security_group_ids
  control_plane_security_group_ids = module.env.control_plane_security_group_ids
  allowed_cidrs                    = var.staging_allowed_cidrs
  github_environment               = "aws-staging"
}

variable "account_id" {
  description = "The nextgen-preview account; the provider refuses any other."
  type        = string
}

variable "cp_database" {
  type    = string
  default = "zitadel"
}

variable "vercel_egress_cidrs" {
  description = "Vercel Static IPs of the cloud project (fra1, iad1), from the Vercel dashboard."
  type        = list(string)
}

variable "staging" {
  description = "AWS staging. null: nothing is made. domain: its own Route 53 zone; dns_ready once the parent delegates to it; running once the deploy workflow registered the first task definitions."
  type = object({
    domain    = string
    dns_ready = optional(bool, false)
    running   = optional(bool, false)
  })
  default = null
}

variable "staging_allowed_cidrs" {
  description = "If not empty, only these sources reach AWS staging (repository variable STAGING_ALLOWED_CIDRS, a JSON list)."
  type        = list(string)
  default     = []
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

output "datadog_secret_arns" {
  description = "The apply job writes the Datadog API key into these."
  value       = concat(module.env.datadog_secret_arns, flatten(module.staging[*].datadog_secret_arns))
}

output "staging" {
  description = "Name servers to delegate to, the outbound addresses, and what the aws-staging environment needs."
  value = var.staging == null ? null : {
    name_servers     = module.staging[0].name_servers
    nat_addresses    = module.staging[0].nat_addresses
    deploy_role_arn  = module.staging[0].deploy_role_arn
    app_secret_name  = module.staging[0].app_secret_name
    deploy_parameter = module.staging[0].deploy_parameter
  }
}
