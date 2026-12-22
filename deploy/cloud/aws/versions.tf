terraform {
  required_version = ">= 1.13.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.75"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.9"
    }
  }

  # The bucket comes from bootstrap.yaml and is named on `tofu init`.
  backend "s3" {
    key          = "trial"
    region       = "eu-central-1"
    use_lockfile = true
  }
}

provider "aws" {
  region = "eu-central-1"

  default_tags {
    tags = {
      managed-by = "opentofu"
      root       = "deploy-cloud-aws"
    }
  }
}

variable "images" {
  description = "Image URI, by digest, of each image bundle.json names."
  type        = map(string)
}

locals {
  name = "nextgen-trial"
}
