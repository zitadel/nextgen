variable "name" {
  description = "e.g. nextgen-staging-eu1; names the cluster, the task family, the load balancer and the roles."
  type        = string
}

variable "cell" {
  description = "The cell this region runs: eu1, us1."
  type        = string
}

variable "network" {
  description = "The region's VPC (modules/environment output networks)."
  type = object({
    vpc_id              = string
    cidr                = string
    internet_gateway_id = string
  })
}

variable "database_security_group_ids" {
  description = "The clusters' security groups in this region; the tasks may reach Postgres there."
  type        = list(string)
}

variable "control_plane_security_group_id" {
  description = "The control plane cluster's security group in this region, which every region's NAT addresses may reach on Postgres."
  type        = string
}

variable "az_count" {
  description = "Zones the tasks, the load balancer and the NAT gateway use; one published outbound address each."
  type        = number
  default     = 2
}

variable "app_secret_arn" {
  description = "The environment's app secret in this region (a replica outside eu-central-1)."
  type        = string
}

variable "zone_id" {
  type = string
}

variable "domain" {
  description = "The environment's host, served from every region (latency routing)."
  type        = string
}

variable "cell_host" {
  description = "This region's own host, which the other cells reach it at (NEXTGEN_CELL_BASES)."
  type        = string
}

variable "dns_ready" {
  description = "The zone is delegated: certificates validate, so the load balancer, its records and the service can exist."
  type        = bool
}

variable "running" {
  description = "The deploy workflow registered the first task definition: the service can be created."
  type        = bool
}

variable "task_count" {
  type    = number
  default = 1
}

variable "allowed_cidrs" {
  description = "If not empty, only these sources (and the NAT addresses of every region) reach the load balancer."
  type        = list(string)
  default     = []
}

variable "nat_cidrs" {
  description = "The NAT addresses of every region of the environment, as /32s: hops between cells come from there."
  type        = list(string)
  default     = []
}

variable "log_retention_days" {
  type    = number
  default = 30
}

variable "tags" {
  type    = map(string)
  default = {}
}
