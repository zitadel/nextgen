data "aws_availability_zones" "available" {
  state = "available"
}

resource "aws_vpc" "trial" {
  cidr_block           = "10.80.0.0/16"
  enable_dns_hostnames = true
  tags                 = { Name = local.name }
}

# CloudFront's private connection to the load balancer needs one, although no
# traffic of its own passes it.
resource "aws_internet_gateway" "trial" {
  vpc_id = aws_vpc.trial.id
  tags   = { Name = local.name }
}

# The task's subnets. It takes a public address to reach ECR, Secrets Manager
# and the internet, which saves a NAT gateway; its security group admits only
# the load balancer.
resource "aws_subnet" "task" {
  count             = 2
  vpc_id            = aws_vpc.trial.id
  availability_zone = data.aws_availability_zones.available.names[count.index]
  cidr_block        = cidrsubnet(aws_vpc.trial.cidr_block, 8, count.index)
  tags              = { Name = "${local.name}-task-${count.index}" }
}

resource "aws_route_table" "task" {
  vpc_id = aws_vpc.trial.id
  tags   = { Name = "${local.name}-task" }

  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.trial.id
  }
}

resource "aws_route_table_association" "task" {
  count          = 2
  subnet_id      = aws_subnet.task[count.index].id
  route_table_id = aws_route_table.task.id
}

# The load balancer's and the database's: no route out of the network.
resource "aws_subnet" "private" {
  count             = 2
  vpc_id            = aws_vpc.trial.id
  availability_zone = data.aws_availability_zones.available.names[count.index]
  cidr_block        = cidrsubnet(aws_vpc.trial.cidr_block, 8, 10 + count.index)
  tags              = { Name = "${local.name}-private-${count.index}" }
}

data "aws_ec2_managed_prefix_list" "cloudfront" {
  name = "com.amazonaws.global.cloudfront.origin-facing"
}

resource "aws_security_group" "alb" {
  name        = "${local.name}-alb"
  description = "The load balancer: CloudFront only"
  vpc_id      = aws_vpc.trial.id
}

resource "aws_vpc_security_group_ingress_rule" "alb" {
  security_group_id = aws_security_group.alb.id
  prefix_list_id    = data.aws_ec2_managed_prefix_list.cloudfront.id
  ip_protocol       = "tcp"
  from_port         = 80
  to_port           = 80
}

resource "aws_vpc_security_group_egress_rule" "alb" {
  security_group_id            = aws_security_group.alb.id
  referenced_security_group_id = aws_security_group.task.id
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8080
}

resource "aws_security_group" "task" {
  name        = "${local.name}-task"
  description = "The bundle: the load balancer reaches the router"
  vpc_id      = aws_vpc.trial.id
}

resource "aws_vpc_security_group_ingress_rule" "task" {
  security_group_id            = aws_security_group.task.id
  referenced_security_group_id = aws_security_group.alb.id
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8080
}

resource "aws_vpc_security_group_egress_rule" "task" {
  security_group_id = aws_security_group.task.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "-1"
}

resource "aws_security_group" "database" {
  name        = "${local.name}-database"
  description = "The database: the bundle only"
  vpc_id      = aws_vpc.trial.id
}

resource "aws_vpc_security_group_ingress_rule" "database" {
  security_group_id            = aws_security_group.database.id
  referenced_security_group_id = aws_security_group.task.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
}
