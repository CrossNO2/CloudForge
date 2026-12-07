variable "name_prefix" {
  description = "Resource name prefix (e.g., cloudforge-dev)."
  type        = string
}

variable "aws_region" {
  description = "AWS region for CloudWatch Logs configuration."
  type        = string
}

variable "vpc_id" {
  description = "Target VPC ID."
  type        = string
}

variable "public_subnet_ids" {
  description = "Public subnet IDs for the ClubHub ALB."
  type        = list(string)
}

variable "private_app_subnet_ids" {
  description = "Private app subnet IDs for ClubHub ECS tasks."
  type        = list(string)
}

variable "monthly_budget_usd" {
  description = "Monthly AWS FinOps cap (USD) triggering budget alerts."
  type        = number
  default     = 25
}

variable "budget_alert_emails" {
  description = "Alert subscriber emails for 80% actual / 100% forecasted budget thresholds."
  type        = list(string)
  default     = []
}

variable "tags" {
  description = "Common resource tags."
  type        = map(string)
  default     = {}
}
