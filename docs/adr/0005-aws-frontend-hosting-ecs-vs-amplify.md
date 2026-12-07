# ADR-0005: AWS Frontend Hosting — ECS Fargate + ALB vs AWS Amplify Hosting

- **Status**: Accepted
- **Date**: 2026-12-07
- **Authors**: Project Owner (Cross), Antigravity (Orchestrator)

## Context

`apps/web` uses Next.js App Router (`output: "standalone"`) acting as a stateful BFF that manages `HttpOnly` cookies, communicates over HTTP with six private Go microservices (`identity-service`, `member-service`, `organization-service`, `event-service`, `attendance-service`, `dashboard-service`), and accesses a Redis/Valkey `SessionStore` ([ADR-0004](./0004-nextjs-bff-session-and-csrf.md)). We must choose the AWS hosting platform for `apps/web` starting in `M11` / `M12`.

## Decision

We will deploy `apps/web` as a **Docker container on AWS ECS Fargate behind the public Application Load Balancer (ALB)** within the same CloudForge AWS VPC as the Go microservices.

## Comparison Summary

| Criterion | AWS Amplify Hosting | Next.js Container on AWS ECS Fargate + ALB |
|---|---|---|
| **Runtime & BFF Compatibility** | Managed SSR wrapper with platform-specific cookie/streaming/VPC constraints | 100% parity with `apps/web/Dockerfile` standalone Node runtime tested in Docker Compose (`M10`) |
| **Private VPC Access to Go & Redis** | External to the application VPC by default; would require exposing Go endpoints publicly or managing extra gateways | Native private subnet access to all 6 Go services + ElastiCache/Valkey via security groups & Cloud Map/internal ALB — **zero public Go API exposure** |
| **Same-Origin Cookie Topology** | Cross-origin / split routing headaches if ALB owns APIs | Single public ALB (`clubhub.example.com`) routes all paths cleanly on one origin |
| **Secrets, IAM & Logging** | Separate Amplify env/log pipeline | Unified AWS Secrets Manager, Task Execution IAM roles, CloudWatch Logs, OpenTelemetry (`M13`), and Terraform IaC (`M12`) |
| **Estimated MVP Cost** | Low for tiny traffic, but public API/NAT exposure offsets savings | ~$9–$12/month for 1 minimal Fargate task (`0.25 vCPU`, `0.5 GB`) sharing the existing CloudForge ALB |
| **Engineering Learning Value** | High abstraction; skips container orchestration | Reinforces real ECR, ECS, ALB, Terraform, and CI/CD workflows central to CloudForge |

## Consequences

### Positive
- Keeps all 6 Go services and RDS PostgreSQL completely inside private VPC subnets with zero direct internet exposure.
- Reuses one unified Docker → ECR → ECS → CloudWatch → Terraform operational pipeline across frontend and backend.

### Negative / Trade-offs
- Requires managing an ECS Service, Task Definition, Target Group, and ALB listener rule for `apps/web` in Terraform (`M11`–`M12`).
