# Being removed: Datadog is gone. This root now declares nothing, so its
# apply destroys what it made in the management account (the
# nextgen-org-datadog role, the account registration and the Cloud Cost
# config). A follow-up deletes the root once that apply has run.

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

variable "account_id" {
  description = "The management account; the provider refuses any other."
  type        = string
}
