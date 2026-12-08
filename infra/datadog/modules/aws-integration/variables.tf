variable "aws_account_id" {
  type = string
}

variable "environment" {
  type = string
}

variable "regions" {
  description = "Regions Datadog polls; only where nextgen runs."
  type        = list(string)
  default     = ["eu-central-1", "us-east-1"]
}

variable "datadog_aws_account_id" {
  description = "The AWS account Datadog assumes roles from (Datadog docs, AWS integration, for our Datadog site)."
  type        = string
  default     = "464622532012"
}
