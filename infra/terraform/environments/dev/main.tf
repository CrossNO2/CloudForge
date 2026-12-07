locals {
  name_prefix = "${var.project_name}-${var.environment}"
  tags = {
    Project     = var.project_name
    Environment = var.environment
    ManagedBy   = "terraform"
  }
}

module "vpc" {
  source             = "../../modules/vpc"
  name_prefix        = local.name_prefix
  enable_nat_gateway = var.enable_nat_gateway
  tags               = local.tags
}

module "ecs_clubhub" {
  source                 = "../../modules/ecs-clubhub"
  name_prefix            = local.name_prefix
  aws_region             = var.aws_region
  vpc_id                 = module.vpc.vpc_id
  public_subnet_ids      = module.vpc.public_subnet_ids
  private_app_subnet_ids = module.vpc.private_app_subnet_ids
  monthly_budget_usd     = var.monthly_budget_usd
  budget_alert_emails    = var.budget_alert_emails
  tags                   = local.tags
}

module "data" {
  source                        = "../../modules/data"
  name_prefix                   = local.name_prefix
  environment                   = var.environment
  vpc_id                        = module.vpc.vpc_id
  private_db_subnet_ids         = module.vpc.private_db_subnet_ids
  allowed_ecs_security_group_id = module.ecs_clubhub.ecs_security_group_id
  tags                          = local.tags
}
