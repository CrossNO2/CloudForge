variable "name_prefix" {
  description = "Resource name prefix (e.g., cloudforge-dev)."
  type        = string
}

variable "vpc_cidr" {
  description = "CIDR block for ClubHub VPC."
  type        = string
  default     = "10.20.0.0/16"
}

variable "azs" {
  description = "List of two availability zones."
  type        = list(string)
  default     = ["ap-southeast-1a", "ap-southeast-1b"]
}

variable "enable_nat_gateway" {
  description = "Provision single NAT gateway for private subnets (disabled in dev by default to minimize hourly cost)."
  type        = bool
  default     = false
}

variable "tags" {
  description = "Common resource tags."
  type        = map(string)
  default     = {}
}
