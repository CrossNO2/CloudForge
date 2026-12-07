output "alb_dns_name" {
  value = aws_lb.clubhub.dns_name
}

output "ecs_cluster_name" {
  value = aws_ecs_cluster.clubhub.name
}

output "ecs_security_group_id" {
  value = aws_security_group.ecs_tasks.id
}

output "ecr_repository_urls" {
  value = { for k, v in aws_ecr_repository.services : k => v.repository_url }
}

output "ecs_execution_role_arn" {
  value = aws_iam_role.ecs_execution.arn
}

output "ecs_task_role_arn" {
  value = aws_iam_role.ecs_task.arn
}
