variable "name" {
  description = "The app environment in this account: staging."
  type        = string
}

variable "environment" {
  description = "The account's environment (preview or prod), for tags and Datadog."
  type        = string
}

variable "domain" {
  description = "The host the environment answers at, a Route 53 zone of its own; the cells get eu1.<domain> and us1.<domain>."
  type        = string
}

variable "dns_ready" {
  description = "The parent zone delegates to this zone's name servers (output name_servers)."
  type        = bool
}

variable "running" {
  description = "The deploy workflow has registered the first task definitions."
  type        = bool
}

variable "networks" {
  description = "modules/environment output networks."
  type = map(object({
    vpc_id              = string
    cidr                = string
    internet_gateway_id = string
  }))
}

variable "database_security_group_ids" {
  description = "modules/environment output database_security_group_ids."
  type        = map(list(string))
}

variable "control_plane_security_group_ids" {
  description = "modules/environment output control_plane_security_group_ids."
  type        = map(string)
}

variable "allowed_cidrs" {
  description = "If not empty, only these sources reach the hosts (plus the NAT addresses)."
  type        = list(string)
  default     = []
}

variable "github_repository" {
  type    = string
  default = "zitadel/nextgen"
}

variable "github_environment" {
  description = "The GitHub environment the deploy workflow runs in; the only one the deploy role trusts."
  type        = string
}

variable "tags" {
  type    = map(string)
  default = {}
}
