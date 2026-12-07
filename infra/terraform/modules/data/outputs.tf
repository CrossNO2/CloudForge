output "rds_endpoint" {
  value = aws_db_instance.postgres.endpoint
}

output "rds_master_user_secret_arn" {
  value = try(aws_db_instance.postgres.master_user_secret[0].secret_arn, "")
}

output "redis_host" {
  value = aws_elasticache_cluster.session_store.cache_nodes[0].address
}
