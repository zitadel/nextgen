output "nat_addresses" {
  description = "The outbound addresses of this region, for the published list."
  value       = aws_eip.nat[*].public_ip
}

output "repository_arn" {
  value = aws_ecr_repository.launcher.arn
}

output "role_arns" {
  value = [aws_iam_role.execution.arn, aws_iam_role.task.arn]
}

output "log_group_name" {
  value = aws_cloudwatch_log_group.this.name
}

output "deploy" {
  description = "What the deploy workflow needs in this region (the deploy-config parameter)."
  value = {
    region          = local.region
    cell            = var.cell
    cluster         = aws_ecs_cluster.this.name
    service         = var.cell
    family          = var.name
    repository      = aws_ecr_repository.launcher.repository_url
    subnets         = aws_subnet.private[*].id
    security_group  = aws_security_group.task.id
    execution_role  = aws_iam_role.execution.arn
    task_role       = aws_iam_role.task.arn
    log_group       = aws_cloudwatch_log_group.this.name
    app_secret      = var.app_secret_arn
    host            = var.cell_host
    service_created = length(aws_ecs_service.this) > 0
  }
}

output "cluster_arn" {
  value = aws_ecs_cluster.this.arn
}
