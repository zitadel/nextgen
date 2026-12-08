# The first database monitors for one environment, as in the AWS databases
# doc: replication lag of the cp copies, RPO lag, writer changes, commit
# latency, connections, and requests the cells failed closed on.
#
# Metric names follow Datadog's AWS RDS integration. Check each in the
# metrics explorer once the integration reports, before relying on a page.

terraform {
  required_providers {
    datadog = {
      source  = "DataDog/datadog"
      version = "~> 3.60"
    }
  }
}

locals {
  env  = var.environment
  tags = ["env:${var.environment}", "project:nextgen", "team:${var.team}", "managed-by:opentofu"]
  cp   = join(" OR ", [for c in var.cp_copy_cluster_ids : "dbclusteridentifier:${c}"])
  all  = join(" OR ", [for c in var.cluster_ids : "dbclusteridentifier:${c}"])
}

resource "datadog_monitor" "cp_copy_lag" {
  name    = "[nextgen ${local.env}] cp copy replication lag in {{dbclusteridentifier.name}}"
  type    = "metric alert"
  query   = "max(last_5m):max:aws.rds.aurora_global_db_replication_lag{${local.cp}} by {dbclusteridentifier} > 5000"
  message = <<-EOT
    The control plane copy {{dbclusteridentifier.name}} is {{value}} ms behind the writer.
    Above 5 s, cells read platform data from the primary instead (slower, not wrong);
    past 45 s with the primary unreachable they fail closed for console sign-ins.
    Runbook: docs/runbooks/aws-databases.md
    ${var.notify}
  EOT
  monitor_thresholds {
    warning  = 1000
    critical = 5000
  }
  require_full_window = false
  notify_no_data      = false
  tags                = local.tags
}

resource "datadog_monitor" "rpo_lag" {
  name    = "[nextgen ${local.env}] global database RPO lag in {{dbclusteridentifier.name}}"
  type    = "metric alert"
  query   = "max(last_5m):max:aws.rds.aurora_global_db_rpolag{${local.all}} by {dbclusteridentifier} > 20000"
  message = <<-EOT
    {{dbclusteridentifier.name}} could lose {{value}} ms of writes in an unplanned failover.
    ${var.notify}
  EOT
  monitor_thresholds {
    warning  = 5000
    critical = 20000
  }
  notify_no_data = false
  tags           = local.tags
}

resource "datadog_monitor" "commit_latency" {
  name    = "[nextgen ${local.env}] commit latency on {{dbclusteridentifier.name}}"
  type    = "metric alert"
  query   = "avg(last_10m):avg:aws.rds.commit_latency{${local.all}} by {dbclusteridentifier} > 50"
  message = <<-EOT
    Commits on {{dbclusteridentifier.name}} take {{value}} ms (normal is about 3 to 4 ms on Aurora).
    ${var.notify}
  EOT
  monitor_thresholds {
    warning  = 10
    critical = 50
  }
  notify_no_data = false
  tags           = local.tags
}

resource "datadog_monitor" "connections" {
  name    = "[nextgen ${local.env}] connections on {{dbinstanceidentifier.name}}"
  type    = "metric alert"
  query   = "max(last_10m):max:aws.rds.database_connections{${local.all}} by {dbinstanceidentifier} > ${floor(var.max_connections * 0.9)}"
  message = <<-EOT
    {{dbinstanceidentifier.name}} has {{value}} connections, close to its limit of ${var.max_connections}.
    ${var.notify}
  EOT
  monitor_thresholds {
    warning  = floor(var.max_connections * 0.7)
    critical = floor(var.max_connections * 0.9)
  }
  notify_no_data = false
  tags           = local.tags
}

resource "datadog_monitor" "writer_changed" {
  name    = "[nextgen ${local.env}] database writer changed"
  type    = "event-v2 alert"
  query   = "events(\"source:amazon_rds (failover OR switchover) env:${local.env}\").rollup(\"count\").last(\"5m\") > 0"
  message = <<-EOT
    An RDS failover or switchover happened. After an unplanned promotion of a cp copy,
    raise the platform epoch (runbook) so sessions issued before it are refused.
    ${var.notify}
  EOT
  monitor_thresholds {
    critical = 0
  }
  tags = local.tags
}

# The cells tag each request's server span with how platform data was read.
resource "datadog_monitor" "fail_closed" {
  name    = "[nextgen ${local.env}] cells failing closed on platform auth"
  type    = "trace-analytics alert"
  query   = "trace-analytics(\"env:${local.env} @zitadel.platform.fail_closed:true\").rollup(\"count\").last(\"5m\") > 20"
  message = <<-EOT
    Cells refused {{value}} platform requests in 5 minutes because neither the cp copy
    nor the primary could be read in time. Console users are signed out.
    ${var.notify}
  EOT
  monitor_thresholds {
    warning  = 1
    critical = 20
  }
  tags = local.tags
}
