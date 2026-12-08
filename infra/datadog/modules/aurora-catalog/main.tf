# Software Catalog datastores for one environment's Aurora clusters: the cp
# (its global writer and the read-only copies cells read) and one per cell.
# The catalog API takes no dependsOn/dependencyOf on datastores (only
# componentOf, lifecycle, tier, type); the zitadel.server -> datastore edge
# comes from APM once the remapping rule below names the inferred entities.
#
# APM names an inferred datastore by peer.db.name alone, the database name,
# which on preview is one per branch (preview_<branch>_<hash>). The DB spans
# also carry server.address, the endpoint host (peer.hostname). An inferred
# entity remapping rule (Datadog UI only, no API) renames them by cluster;
# metadata.name below must equal the name that rule produces. See
# docs/runbooks/aws-databases.md.

terraform {
  required_providers {
    datadog = {
      source  = "DataDog/datadog"
      version = "~> 3.60"
    }
  }
}

locals {
  prefix = "nextgen-${var.environment}"
  datastores = {
    cp = {
      display     = "Aurora control plane (${var.environment})"
      description = "Platform data: console users, sessions, authorization, project placement. Global database, writer in eu-central-1; cells read their region's copy."
      clusters    = var.cp_cluster_ids
    }
    eu1 = {
      display     = "Aurora cell eu1 (${var.environment})"
      description = "Customer projects resident in the EU."
      clusters    = [var.cell_cluster_ids.eu1]
    }
    us1 = {
      display     = "Aurora cell us1 (${var.environment})"
      description = "Customer projects resident in the US."
      clusters    = [var.cell_cluster_ids.us1]
    }
  }
}

resource "datadog_software_catalog" "datastore" {
  for_each = local.datastores
  entity = yamlencode({
    apiVersion = "v3"
    kind       = "datastore"
    metadata = {
      name        = "${local.prefix}-${each.key}"
      displayName = each.value.display
      description = each.value.description
      tags = concat(
        ["env:${var.environment}", "project:nextgen", "managed-by:opentofu"],
        [for c in each.value.clusters : "dbclusteridentifier:${c}"],
      )
      links = [
        {
          name = "Runbook"
          type = "runbook"
          url  = "https://github.com/zitadel/nextgen/blob/main/docs/runbooks/aws-databases.md"
        },
        {
          name = "Monitors"
          type = "other"
          url  = "https://${var.app_host}/monitors/manage?q=${urlencode("tag:\"project:nextgen\" tag:\"env:${var.environment}\"")}"
        },
        {
          name = "RDS metrics"
          type = "dashboard"
          url  = "https://${var.app_host}/metric/explorer?exp_metric=aws.rds.commit_latency&exp_scope=${urlencode(join(",", [for c in each.value.clusters : "dbclusteridentifier:${c}"]))}&exp_group=dbclusteridentifier"
        },
      ]
    }
    spec = {
      lifecycle = var.stage
      tier      = var.tier
      type      = "postgres"
    }
    datadog = {
      logs = [{
        name  = "Postgres log"
        query = "@aws.awslogs.logGroup:(${join(" OR ", [for c in each.value.clusters : "\"/aws/rds/cluster/${c}/postgresql\""])})"
      }]
    }
  })
}
