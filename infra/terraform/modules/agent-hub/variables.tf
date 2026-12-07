variable "project_name" {
  description = "Project prefix for CloudForge Agent Hub resources."
  type        = string
  default     = "cloudforge"
}

variable "environment" {
  description = "Deployment environment (dev, staging, prod)."
  type        = string
  default     = "dev"
}

variable "aws_region" {
  description = "AWS region for ECS, S3, CloudWatch, and Secrets Manager."
  type        = string
  default     = "ap-southeast-1"
}

variable "vpc_id" {
  description = "Target VPC ID shared or dedicated to Agent Hub."
  type        = string
}

variable "private_subnet_ids" {
  description = "Private subnet IDs for isolated Agent Hub Fargate tasks."
  type        = list(string)
}

variable "public_subnet_ids" {
  description = "Public subnet IDs for external ingress/ALB when enabled."
  type        = list(string)
  default     = []
}

variable "agent_hub_api_image" {
  description = "Container image URI for services/agent-hub-api."
  type        = string
}

variable "agent_hub_web_image" {
  description = "Container image URI for apps/agent-hub."
  type        = string
}

variable "monthly_budget_usd" {
  description = "Monthly AWS FinOps budget threshold for Agent Hub resources (USD)."
  type        = number
  default     = 15
}

variable "budget_alert_emails" {
  description = "Subscriber emails for 80% actual / 100% forecasted AWS Budget alerts."
  type        = list(string)
  default     = []
}
