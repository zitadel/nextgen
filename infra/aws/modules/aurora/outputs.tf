output "cluster_arn" {
  value = aws_rds_cluster.this.arn
}

output "cluster_id" {
  value = aws_rds_cluster.this.id
}

output "writer_endpoint" {
  description = "The cluster's own writer endpoint (empty in meaning on a secondary until it is promoted)."
  value       = aws_rds_cluster.this.endpoint
}

output "reader_endpoint" {
  description = "The cluster-ro endpoint: what a cell reads the control plane's copy through."
  value       = aws_rds_cluster.this.reader_endpoint
}

output "security_group_id" {
  value = aws_security_group.this.id
}

output "log_group_name" {
  value = aws_cloudwatch_log_group.postgresql.name
}
