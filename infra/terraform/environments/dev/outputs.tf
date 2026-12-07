output "vpc_id" {
  value = module.vpc.vpc_id
}

output "alb_dns_name" {
  value = module.ecs_clubhub.alb_dns_name
}

output "ecs_cluster_name" {
  value = module.ecs_clubhub.ecs_cluster_name
}

output "ecr_repository_urls" {
  value = module.ecs_clubhub.ecr_repository_urls
}

output "rds_endpoint" {
  value = module.data.rds_endpoint
}

output "redis_host" {
  value = module.data.redis_host
}
