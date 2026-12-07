output "ecs_cluster_name" {
  description = "ECS Fargate cluster name for CloudForge Agent Hub."
  value       = aws_ecs_cluster.agent_hub.name
}

output "artifacts_bucket_name" {
  description = "Encrypted S3 bucket storing Agent Hub workflow artifacts."
  value       = aws_s3_bucket.artifacts.bucket
}

output "gemini_secret_arn" {
  description = "Secrets Manager ARN holding the Gemini API key."
  value       = aws_secretsmanager_secret.gemini_api_key.arn
}

output "database_secret_arn" {
  description = "Secrets Manager ARN holding the isolated agent_hub_db URL."
  value       = aws_secretsmanager_secret.agent_hub_db_url.arn
}

output "budget_name" {
  description = "Monthly AWS Budget alert resource name."
  value       = aws_budgets_budget.agent_hub_monthly.name
}
