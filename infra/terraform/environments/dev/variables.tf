variable "aws_region" {
  description = "Target AWS region."
  type        = string
  default     = "ap-southeast-1"
}

variable "project_name" {
  description = "Project prefix."
  type        = string
  default     = "cloudforge"
}

variable "environment" {
  description = "Environment name."
  type        = string
  default     = "dev"
}

variable "enable_nat_gateway" {
  description = "Disabled by default in dev to avoid NAT Gateway hourly charges until approved."
  type        = bool
  default     = false
}

variable "monthly_budget_usd" {
  description = "Monthly FinOps cap in USD."
  type        = number
  default     = 25
}

variable "budget_alert_emails" {
  description = "Emails receiving AWS Budget threshold notifications."
  type        = list(string)
  default     = []
}
