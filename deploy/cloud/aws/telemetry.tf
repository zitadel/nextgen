# Traces and metrics from all five containers. They send OTLP to the
# CloudWatch agent beside them, which signs it and passes it on: spans to
# Transaction Search (bootstrap.yaml turns that on), metrics to CloudWatch.
# Logs stay on the containers' output, in the log group: every line of the
# server's names its trace, and the spans name the log group.
locals {
  telemetry = {
    OTEL_EXPORTER_OTLP_ENDPOINT = "http://127.0.0.1:4318"
    OTEL_RESOURCE_ATTRIBUTES = join(",", [
      "deployment.environment.name=preview",
      "cloud.region=eu-central-1",
      "aws.log.group.names=${aws_cloudwatch_log_group.bundle.name}",
    ])
  }

  # Without the agent the bundle still serves, so it is not essential.
  agent = {
    name = "telemetry"
    # 1.300076.0b2314
    image       = "public.ecr.aws/cloudwatch-agent/cloudwatch-agent@sha256:c725bf8dbe54a1d55461b210eab163899aebb8eb7138f6b5e062afe2b512cf85"
    memory      = 256
    essential   = false
    environment = [{ name = "CW_CONFIG_CONTENT", value = jsonencode({ opentelemetry = { collect = { otlp = {} } } }) }]
  }
}

# The containers share this role, because ECS gives a task one. It can write
# telemetry and nothing else.
resource "aws_iam_role" "task" {
  name               = "${local.name}-task"
  assume_role_policy = data.aws_iam_policy_document.ecs.json
}

data "aws_iam_policy_document" "task" {
  statement {
    actions   = ["cloudwatch:PutMetricData", "xray:PutTelemetryRecords", "xray:PutTraceSegments"]
    resources = ["*"]
  }
}

resource "aws_iam_role_policy" "task" {
  name   = "telemetry"
  role   = aws_iam_role.task.id
  policy = data.aws_iam_policy_document.task.json
}

# Answers with a 5xx, from a container (Target) or, with no healthy task, from
# the load balancer itself (ELB). No traffic is no failure.
resource "aws_cloudwatch_metric_alarm" "errors" {
  alarm_name          = "${local.name}-5xx"
  alarm_description   = "Five or more requests in a minute got a 5xx."
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 5
  evaluation_periods  = 1
  treat_missing_data  = "notBreaching"

  metric_query {
    id          = "errors"
    expression  = "FILL(target, 0) + FILL(elb, 0)"
    label       = "5xx answers"
    return_data = true
  }

  dynamic "metric_query" {
    for_each = { target = "HTTPCode_Target_5XX_Count", elb = "HTTPCode_ELB_5XX_Count" }
    content {
      id = metric_query.key
      metric {
        namespace   = "AWS/ApplicationELB"
        metric_name = metric_query.value
        dimensions  = { LoadBalancer = aws_lb.trial.arn_suffix }
        period      = 60
        stat        = "Sum"
      }
    }
  }
}

# With no task left the load balancer reports no count at all, not zero, and
# an alarm on the count alone waits minutes for one.
resource "aws_cloudwatch_metric_alarm" "down" {
  alarm_name          = "${local.name}-down"
  alarm_description   = "No task passes the load balancer's health check."
  comparison_operator = "LessThanThreshold"
  threshold           = 1
  evaluation_periods  = 1
  treat_missing_data  = "breaching"

  metric_query {
    id          = "tasks"
    expression  = "FILL(healthy, 0)"
    label       = "Healthy tasks"
    return_data = true
  }

  metric_query {
    id = "healthy"
    metric {
      namespace   = "AWS/ApplicationELB"
      metric_name = "HealthyHostCount"
      dimensions  = { LoadBalancer = aws_lb.trial.arn_suffix, TargetGroup = aws_lb_target_group.router.arn_suffix }
      period      = 60
      stat        = "Maximum"
    }
  }
}
