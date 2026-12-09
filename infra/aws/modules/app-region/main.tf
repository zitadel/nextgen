# One region of the hosted cloud's app on ECS Fargate, beside that region's
# databases in the VPC of modules/environment:
#
# - public subnets for the load balancer, private subnets for the tasks, and
#   a regional NAT gateway with our own Elastic IPs, the outbound addresses
#   customers can allowlist;
# - the ECR repository of the cell's launcher image, the ECS cluster, the
#   roles and the log group;
# - once the zone is delegated (dns_ready): the certificate, the public load
#   balancer with WAF, the latency record of the shared host and the cell's
#   own host;
# - once the deploy workflow has registered a task definition (running): the
#   ECS service.
#
# OpenTofu owns what outlives a release. The deploy workflow owns the task
# definitions (image digest, environment, secret references): the service
# names the family and ignores the revision.

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

data "aws_availability_zones" "this" {
  state = "available"
}

data "aws_region" "this" {}

locals {
  azs     = slice(data.aws_availability_zones.this.names, 0, var.az_count)
  region  = data.aws_region.this.region
  tags    = merge(var.tags, { "nextgen:cell" = var.cell })
  serving = var.dns_ready ? 1 : 0
  port    = 8080
}

# --- network -------------------------------------------------------------------
# The database subnets take cidrsubnet(cidr, 4, 0..2). The load balancer's
# public subnets are /24s from 10.x.64.0, the tasks' private subnets /20s
# from 10.x.128.0.

resource "aws_subnet" "public" {
  count             = length(local.azs)
  vpc_id            = var.network.vpc_id
  availability_zone = local.azs[count.index]
  cidr_block        = cidrsubnet(var.network.cidr, 8, 64 + count.index)
  tags              = merge(local.tags, { Name = "${var.name}-public-${local.azs[count.index]}" })
}

resource "aws_route_table" "public" {
  vpc_id = var.network.vpc_id
  tags   = merge(local.tags, { Name = "${var.name}-public" })

  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = var.network.internet_gateway_id
  }
}

resource "aws_route_table_association" "public" {
  count          = length(aws_subnet.public)
  subnet_id      = aws_subnet.public[count.index].id
  route_table_id = aws_route_table.public.id
}

resource "aws_subnet" "private" {
  count             = length(local.azs)
  vpc_id            = var.network.vpc_id
  availability_zone = local.azs[count.index]
  cidr_block        = cidrsubnet(var.network.cidr, 4, 8 + count.index)
  tags              = merge(local.tags, { Name = "${var.name}-private-${local.azs[count.index]}" })
}

# One address per zone, ours for as long as the environment exists: the list
# customers allowlist. A new address is published before it is used.
resource "aws_eip" "nat" {
  count  = length(local.azs)
  domain = "vpc"
  tags   = merge(local.tags, { Name = "${var.name}-nat-${local.azs[count.index]}" })
}

# A regional NAT gateway in manual mode: it needs no public subnet, spans the
# zones listed here and sends from exactly these addresses.
resource "aws_nat_gateway" "this" {
  availability_mode = "regional"
  connectivity_type = "public"
  vpc_id            = var.network.vpc_id
  tags              = merge(local.tags, { Name = var.name })

  dynamic "availability_zone_address" {
    for_each = local.azs
    content {
      availability_zone = availability_zone_address.value
      allocation_ids    = [aws_eip.nat[availability_zone_address.key].allocation_id]
    }
  }
}

resource "aws_route_table" "private" {
  vpc_id = var.network.vpc_id
  tags   = merge(local.tags, { Name = "${var.name}-private" })

  route {
    cidr_block     = "0.0.0.0/0"
    nat_gateway_id = aws_nat_gateway.this.id
  }
}

resource "aws_route_table_association" "private" {
  count          = length(aws_subnet.private)
  subnet_id      = aws_subnet.private[count.index].id
  route_table_id = aws_route_table.private.id
}

# --- security groups -------------------------------------------------------------

resource "aws_security_group" "lb" {
  name        = "${var.name}-lb"
  description = "The public load balancer of ${var.name}"
  vpc_id      = var.network.vpc_id
  tags        = local.tags
}

resource "aws_vpc_security_group_ingress_rule" "lb" {
  for_each          = toset(["80", "443"])
  security_group_id = aws_security_group.lb.id
  cidr_ipv4         = "0.0.0.0/0"
  from_port         = tonumber(each.value)
  to_port           = tonumber(each.value)
  ip_protocol       = "tcp"
  description       = "HTTP${each.value == "443" ? "S" : ""} from anywhere; WAF decides who gets through"
}

resource "aws_vpc_security_group_egress_rule" "lb_to_tasks" {
  security_group_id            = aws_security_group.lb.id
  referenced_security_group_id = aws_security_group.task.id
  from_port                    = local.port
  to_port                      = local.port
  ip_protocol                  = "tcp"
  description                  = "To the tasks"
}

resource "aws_security_group" "task" {
  name        = "${var.name}-task"
  description = "The tasks of ${var.name}"
  vpc_id      = var.network.vpc_id
  tags        = local.tags
}

resource "aws_vpc_security_group_ingress_rule" "task_from_lb" {
  security_group_id            = aws_security_group.task.id
  referenced_security_group_id = aws_security_group.lb.id
  from_port                    = local.port
  to_port                      = local.port
  ip_protocol                  = "tcp"
  description                  = "From the load balancer"
}

# Out through the NAT gateway (Datadog, identity providers, webhooks, the
# other region's host) and to the databases.
resource "aws_vpc_security_group_egress_rule" "task" {
  security_group_id = aws_security_group.task.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "-1"
  description       = "Anywhere"
}

resource "aws_vpc_security_group_ingress_rule" "database" {
  # Keyed by position: the ids may not be known until the clusters exist.
  for_each                     = { for i, id in var.database_security_group_ids : tostring(i) => id }
  security_group_id            = each.value
  referenced_security_group_id = aws_security_group.task.id
  from_port                    = 5432
  to_port                      = 5432
  ip_protocol                  = "tcp"
  description                  = "Postgres from the ${var.name} tasks"
}

# The other region's tasks reach this region's control plane cluster over the
# internet, through their NAT: a cell writes platform rows through the global
# database's writer (NEXTGEN_CELL_PLATFORM_PRIMARY_DSN), and the lead serves
# the control plane from it, in whichever region the writer is. Keyed by
# position: the addresses are not known until the Elastic IPs exist.
resource "aws_vpc_security_group_ingress_rule" "control_plane_from_nat" {
  for_each          = { for i, cidr in var.nat_cidrs : tostring(i) => cidr }
  security_group_id = var.control_plane_security_group_id
  cidr_ipv4         = each.value
  from_port         = 5432
  to_port           = 5432
  ip_protocol       = "tcp"
  description       = "Postgres from the ${var.name} NAT addresses"
}

# --- image, cluster, logs ----------------------------------------------------------

resource "aws_ecr_repository" "launcher" {
  name                 = "${var.name}/launcher"
  image_tag_mutability = "IMMUTABLE"
  tags                 = local.tags

  image_scanning_configuration {
    scan_on_push = true
  }
}

resource "aws_ecr_lifecycle_policy" "launcher" {
  repository = aws_ecr_repository.launcher.name
  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Keep the last 50 images: enough to go back several releases"
      selection    = { tagStatus = "any", countType = "imageCountMoreThan", countNumber = 50 }
      action       = { type = "expire" }
    }]
  })
}

resource "aws_ecs_cluster" "this" {
  name = var.name
  tags = local.tags
}

resource "aws_cloudwatch_log_group" "this" {
  name              = "/nextgen/${var.name}"
  retention_in_days = var.log_retention_days
  tags              = local.tags
}

# --- roles ---------------------------------------------------------------------------

data "aws_iam_policy_document" "ecs_tasks" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }
  }
}

# What ECS uses to start a task: pull the image, read the app secret into the
# environment, write the log.
resource "aws_iam_role" "execution" {
  name               = "${var.name}-execution"
  assume_role_policy = data.aws_iam_policy_document.ecs_tasks.json
  tags               = local.tags
}

resource "aws_iam_role_policy_attachment" "execution" {
  role       = aws_iam_role.execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

data "aws_iam_policy_document" "execution" {
  statement {
    actions   = ["secretsmanager:GetSecretValue"]
    resources = [var.app_secret_arn]
  }
}

resource "aws_iam_role_policy" "execution" {
  name   = "app-secret"
  role   = aws_iam_role.execution.name
  policy = data.aws_iam_policy_document.execution.json
}

# What the server itself may call: nothing in AWS but ECS Exec, so a person
# can open a shell in a task while staging is young.
resource "aws_iam_role" "task" {
  name               = "${var.name}-task"
  assume_role_policy = data.aws_iam_policy_document.ecs_tasks.json
  tags               = local.tags
}

data "aws_iam_policy_document" "task" {
  statement {
    actions = [
      "ssmmessages:CreateControlChannel",
      "ssmmessages:CreateDataChannel",
      "ssmmessages:OpenControlChannel",
      "ssmmessages:OpenDataChannel",
    ]
    resources = ["*"]
  }
}

resource "aws_iam_role_policy" "task" {
  name   = "ecs-exec"
  role   = aws_iam_role.task.name
  policy = data.aws_iam_policy_document.task.json
}

# --- certificate --------------------------------------------------------------------

resource "aws_acm_certificate" "this" {
  count                     = local.serving
  domain_name               = var.domain
  subject_alternative_names = [var.cell_host]
  validation_method         = "DNS"
  tags                      = local.tags

  lifecycle {
    create_before_destroy = true
  }
}

# Every region's certificate for the shared host asks for the same record;
# the second region overwrites the first's with the same value.
resource "aws_route53_record" "validation" {
  for_each = local.serving == 0 ? {} : {
    for o in aws_acm_certificate.this[0].domain_validation_options : o.domain_name => o
  }
  zone_id         = var.zone_id
  name            = each.value.resource_record_name
  type            = each.value.resource_record_type
  records         = [each.value.resource_record_value]
  ttl             = 300
  allow_overwrite = true
}

resource "aws_acm_certificate_validation" "this" {
  count                   = local.serving
  certificate_arn         = aws_acm_certificate.this[0].arn
  validation_record_fqdns = [for r in aws_route53_record.validation : r.fqdn]
}

# --- load balancer --------------------------------------------------------------------

resource "aws_lb" "this" {
  count                      = local.serving
  name                       = var.name
  load_balancer_type         = "application"
  internal                   = false
  subnets                    = aws_subnet.public[*].id
  security_groups            = [aws_security_group.lb.id]
  drop_invalid_header_fields = true
  # A request to the control plane may run for minutes (the lead's client
  # waits 5); the balancer must not cut it when no byte moves.
  idle_timeout = 300
  tags         = local.tags
}

resource "aws_lb_target_group" "this" {
  count                = local.serving
  name                 = var.name
  port                 = local.port
  protocol             = "HTTP"
  target_type          = "ip"
  vpc_id               = var.network.vpc_id
  deregistration_delay = 30
  tags                 = local.tags

  health_check {
    path                = "/livez"
    matcher             = "200"
    interval            = 15
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }
}

resource "aws_lb_listener" "https" {
  count             = local.serving
  load_balancer_arn = aws_lb.this[0].arn
  port              = 443
  protocol          = "HTTPS"
  ssl_policy        = "ELBSecurityPolicy-TLS13-1-2-2021-06"
  certificate_arn   = aws_acm_certificate_validation.this[0].certificate_arn
  tags              = local.tags

  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.this[0].arn
  }
}

resource "aws_lb_listener" "http" {
  count             = local.serving
  load_balancer_arn = aws_lb.this[0].arn
  port              = 80
  protocol          = "HTTP"
  tags              = local.tags

  default_action {
    type = "redirect"
    redirect {
      port        = "443"
      protocol    = "HTTPS"
      status_code = "HTTP_301"
    }
  }
}

# --- WAF ------------------------------------------------------------------------------
# The other region's hops come from its NAT addresses and are always let
# through, ahead of the rate limit. With allowed_cidrs set, everyone else
# not on that list is blocked; without it the host is open.

resource "aws_wafv2_ip_set" "nat" {
  count              = local.serving
  name               = "${var.name}-nat"
  scope              = "REGIONAL"
  ip_address_version = "IPV4"
  addresses          = var.nat_cidrs
  tags               = local.tags
}

resource "aws_wafv2_ip_set" "allowed" {
  count              = local.serving == 1 && length(var.allowed_cidrs) > 0 ? 1 : 0
  name               = "${var.name}-allowed"
  scope              = "REGIONAL"
  ip_address_version = "IPV4"
  addresses          = var.allowed_cidrs
  tags               = local.tags
}

resource "aws_wafv2_web_acl" "this" {
  count = local.serving
  name  = var.name
  scope = "REGIONAL"
  tags  = local.tags

  default_action {
    dynamic "allow" {
      for_each = length(var.allowed_cidrs) == 0 ? [1] : []
      content {}
    }
    dynamic "block" {
      for_each = length(var.allowed_cidrs) == 0 ? [] : [1]
      content {}
    }
  }

  rule {
    name     = "hops"
    priority = 0
    action {
      allow {}
    }
    statement {
      ip_set_reference_statement {
        arn = aws_wafv2_ip_set.nat[0].arn
      }
    }
    visibility_config {
      cloudwatch_metrics_enabled = true
      metric_name                = "${var.name}-hops"
      sampled_requests_enabled   = false
    }
  }

  # Per client address over five minutes; generous, since a company's people
  # may share one address.
  rule {
    name     = "rate"
    priority = 1
    action {
      block {}
    }
    statement {
      rate_based_statement {
        limit                 = 6000
        evaluation_window_sec = 300
        aggregate_key_type    = "IP"
      }
    }
    visibility_config {
      cloudwatch_metrics_enabled = true
      metric_name                = "${var.name}-rate"
      sampled_requests_enabled   = true
    }
  }

  dynamic "rule" {
    for_each = aws_wafv2_ip_set.allowed
    content {
      name     = "allowed"
      priority = 2
      action {
        allow {}
      }
      statement {
        ip_set_reference_statement {
          arn = rule.value.arn
        }
      }
      visibility_config {
        cloudwatch_metrics_enabled = true
        metric_name                = "${var.name}-allowed"
        sampled_requests_enabled   = false
      }
    }
  }

  visibility_config {
    cloudwatch_metrics_enabled = true
    metric_name                = var.name
    sampled_requests_enabled   = true
  }
}

resource "aws_wafv2_web_acl_association" "this" {
  count        = local.serving
  resource_arn = aws_lb.this[0].arn
  web_acl_arn  = aws_wafv2_web_acl.this[0].arn
}

# --- DNS --------------------------------------------------------------------------------

# The shared host goes to the region nearest the caller; a region whose load
# balancer has no healthy target drops out.
resource "aws_route53_record" "shared" {
  count          = local.serving
  zone_id        = var.zone_id
  name           = var.domain
  type           = "A"
  set_identifier = local.region

  latency_routing_policy {
    region = local.region
  }

  alias {
    name                   = aws_lb.this[0].dns_name
    zone_id                = aws_lb.this[0].zone_id
    evaluate_target_health = true
  }
}

resource "aws_route53_record" "cell" {
  count   = local.serving
  zone_id = var.zone_id
  name    = var.cell_host
  type    = "A"

  alias {
    name                   = aws_lb.this[0].dns_name
    zone_id                = aws_lb.this[0].zone_id
    evaluate_target_health = false
  }
}

# --- service ------------------------------------------------------------------------------

resource "aws_ecs_service" "this" {
  count                             = var.dns_ready && var.running ? 1 : 0
  name                              = var.cell
  cluster                           = aws_ecs_cluster.this.id
  task_definition                   = var.name # the family: its latest revision, then the deploy's
  desired_count                     = var.task_count
  launch_type                       = "FARGATE"
  enable_execute_command            = true
  health_check_grace_period_seconds = 60
  propagate_tags                    = "SERVICE"
  tags                              = local.tags

  network_configuration {
    subnets          = aws_subnet.private[*].id
    security_groups  = [aws_security_group.task.id]
    assign_public_ip = false
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.this[0].arn
    container_name   = "server"
    container_port   = local.port
  }

  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  lifecycle {
    ignore_changes = [task_definition]
  }

  depends_on = [aws_lb_listener.https]
}
