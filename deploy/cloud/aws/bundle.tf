# One preview as on Cloud Run (cloud-preview.yml): five containers that share
# localhost, with only the router's port reachable. bundle.json describes
# them for this file and for the workflow's test on the runner.
locals {
  url    = "https://${aws_cloudfront_distribution.trial.domain_name}"
  bundle = jsondecode(replace(file("${path.module}/bundle.json"), "__URL__", local.url))
  containers = [
    for name, container in local.bundle : {
      name        = name
      image       = var.images[container.image]
      memory      = container.memory
      essential   = true
      entryPoint  = try(container.entryPoint, null)
      environment = [for key, value in merge(container.environment, local.telemetry) : { name = key, value = value }]
      secrets = [
        for key in try(container.secrets, []) :
        { name = key, valueFrom = "${aws_secretsmanager_secret.server.arn}:${key}::" }
      ]
      portMappings = name == "router" ? [{ containerPort = 8080 }] : []
      # The load balancer asks the router for the server's /readyz, which
      # says nothing about the other three. Each of those checks itself, and
      # the router starts only once they pass: a task with a broken one never
      # answers, so it gets no traffic and the deploy goes back.
      healthCheck = try({
        command     = concat(["CMD"], container.health)
        interval    = 10
        timeout     = 5
        retries     = 3
        startPeriod = 60
      }, null)
      startTimeout = can(container.health) ? 120 : null
      dependsOn = [
        for other, checked in local.bundle : { containerName = other, condition = "HEALTHY" }
        if name == "router" && can(checked.health)
      ]
    }
  ]
}

resource "aws_cloudwatch_log_group" "bundle" {
  name              = local.name
  retention_in_days = 7
}

data "aws_iam_policy_document" "ecs" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }
  }
}

data "aws_iam_policy_document" "execution" {
  statement {
    actions   = ["secretsmanager:GetSecretValue"]
    resources = [aws_secretsmanager_secret.server.arn]
  }
}

# What ECS starts the task with: images, logs and the server's secret. What
# the containers may do is in telemetry.tf.
resource "aws_iam_role" "execution" {
  name               = "${local.name}-execution"
  assume_role_policy = data.aws_iam_policy_document.ecs.json
}

resource "aws_iam_role_policy_attachment" "execution" {
  role       = aws_iam_role.execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

resource "aws_iam_role_policy" "execution" {
  name   = "secrets"
  role   = aws_iam_role.execution.id
  policy = data.aws_iam_policy_document.execution.json
}

resource "aws_ecs_cluster" "trial" {
  name = local.name
}

resource "aws_ecs_task_definition" "bundle" {
  family                   = local.name
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 2048
  memory                   = 4096
  execution_role_arn       = aws_iam_role.execution.arn
  task_role_arn            = aws_iam_role.task.arn

  runtime_platform {
    cpu_architecture        = "ARM64"
    operating_system_family = "LINUX"
  }

  container_definitions = jsonencode([
    for container in concat([local.agent], local.containers) : merge(container, {
      logConfiguration = {
        logDriver = "awslogs"
        options = {
          awslogs-group         = aws_cloudwatch_log_group.bundle.name
          awslogs-region        = "eu-central-1"
          awslogs-stream-prefix = "bundle"
        }
      }
    })
  ])
}

resource "aws_ecs_service" "bundle" {
  name                              = local.name
  cluster                           = aws_ecs_cluster.trial.id
  task_definition                   = aws_ecs_task_definition.bundle.arn
  launch_type                       = "FARGATE"
  desired_count                     = 1
  health_check_grace_period_seconds = 300
  wait_for_steady_state             = true

  network_configuration {
    subnets          = aws_subnet.task[*].id
    security_groups  = [aws_security_group.task.id]
    assign_public_ip = true
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.router.arn
    container_name   = "router"
    container_port   = 8080
  }

  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  # The server migrates before it serves, so it needs both.
  depends_on = [
    aws_lb_listener.http,
    aws_rds_cluster_instance.trial,
    aws_secretsmanager_secret_version.server,
    aws_iam_role_policy.execution,
    aws_iam_role_policy_attachment.execution,
  ]
}
