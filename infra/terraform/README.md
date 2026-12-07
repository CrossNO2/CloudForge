# CloudForge AWS Terraform Foundation (`M11`)

Modular Terraform 1.9+ Infrastructure-as-Code for CloudForge × ClubHub (`ap-southeast-1`):

- `modules/vpc`: Isolated 3-tier VPC (public, private-app, private-db across 2 AZs), IGW, optional NAT gateway (`enable_nat_gateway = false` by default).
- `modules/ecs-clubhub`: Public ALB for `apps/web` (`ADR-0005`), 7 ECR repositories with scan-on-push & keep-10 lifecycle policy, ECS Fargate cluster, CloudWatch logs, least-privilege IAM roles, Secrets Manager slots, and AWS FinOps Budget cap.
- `modules/data`: Private RDS PostgreSQL 16 (`db.t4g.micro`, encrypted, 7-day backup, AWS-managed master secret) + Private ElastiCache Redis 7 (`cache.t4g.micro`, `ADR-0004`) restricted strictly to `ecs_tasks` security group.
- `environments/dev`: Composes `vpc`, `ecs_clubhub`, and `data` with remote S3 + DynamoDB locking example (`backend.tf.example`).

## Governance Gate

> **NEVER execute `terraform apply` without explicit Project Owner AWS account & FinOps cost approval.**

```powershell
cd infra/terraform/environments/dev
terraform init -backend=false
terraform validate
```
