# CloudForge Agent Hub — AWS Infrastructure Module (`AI-08`)

Isolated Terraform 1.9+ module provisioning the CloudForge Hybrid Agent Hub independently from ClubHub business services:

- **ECS Fargate Cluster & Services**: `agent-hub-api` (`:8090`) and `agent-hub-web` (`:3001`) in isolated Fargate tasks.
- **S3 Artifacts Bucket**: Public access blocked, `AES256` server-side encryption, object versioning, and 90-day lifecycle expiration.
- **Secrets Manager & Least-Privilege IAM**: Separate secret slots (`gemini-api-key`, `database-url`) with execution/task roles restricted strictly to Agent Hub resources.
- **AWS FinOps Budget**: `aws_budgets_budget` alerts at 80% actual and 100% forecasted monthly spend.

## Governance Gate

> **NEVER run `terraform apply` without explicit Project Owner AWS account & budget approval.**

```powershell
cd infra/terraform/modules/agent-hub
terraform init -backend=false
terraform validate
```
