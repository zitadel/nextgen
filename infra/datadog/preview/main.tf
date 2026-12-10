# Being removed: Datadog is gone. This root now declares nothing, so its
# apply destroys what it made for preview (the AWS integration and its
# DatadogIntegrationRole, the Aurora monitors and catalog datastores). A
# follow-up deletes the root once that apply has run.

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

variable "account_id" {
  type = string
}
