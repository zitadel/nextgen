variable "name" {
  type = string
}

variable "cidr" {
  description = "VPC CIDR; distinct per region so a later peering or PrivateLink never overlaps."
  type        = string
}

variable "az_count" {
  type    = number
  default = 3
}

variable "tags" {
  type    = map(string)
  default = {}
}
