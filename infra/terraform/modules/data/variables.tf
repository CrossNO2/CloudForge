variable "name_prefix" {
  description = "Resource name prefix (e.g., cloudforge-dev)."
  type        = string
}

variable "environment" {
  description = "Deployment environment."
  type        = string
}

variable "vpc_id" {
  description = "Target VPC ID."
  type        = string
}

variable "private_db_subnet_ids" {
  description = "Isolated DB subnet IDs."
  type        = list(string)
}

variable "allowed_ecs_security_group_id" {
  description = "ECS task security group ID allowed to reach RDS and Redis."
  type        = string
}

variable "tags" {
  description = "Common resource tags."
  type        = map(string)
  default     = {}
}
