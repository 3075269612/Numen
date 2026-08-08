# Quickstart: 可替换的共享持久化

## Prerequisites

- Go 1.22+。
- Docker Desktop 已启动，可拉取 `postgres:16` 镜像。
- 本 feature 真实验收要求本地 PostgreSQL 可用；未启动时共享模式验收保持 pending。

## Setup

启动共享持久化环境（Numen + PostgreSQL）：

```text
cp .env.example .env
docker compose up --build
```

仅构建本地二进制：

```text
go build ./cmd/numen
make build
```

## Shared Mode

本地手动启动两个实例使用同一 DSN：

```text
numen serve --store shared --db-url "postgres://numen:numen@127.0.0.1:5433/numen?sslmode=disable" --addr 127.0.0.1:8787 --review-enabled=false
numen serve --store shared --db-url "postgres://numen:numen@127.0.0.1:5433/numen?sslmode=disable" --addr 127.0.0.1:8788 --review-enabled=false
```

CLI 同样可切换：

```text
numen run status <runId> --store shared --db-url "<DSN>"
numen sessions list --user u1 --store shared --db-url "<DSN>"
```

## Regression

内存与文件模式必须继续通过既有场景：

```text
numen chat --store memory --session s1 --user u1 --message "hi"
numen chat --store file --data-dir .numen-data --session s1 --user u1 --message "hi"
```

## Real Acceptance

### 双实例一致性

1. 实例 A 创建会话并发起 run。
2. 实例 B 查询同一会话、run、trace、工具执行记录、审批、记忆与技能状态。
3. 实例 B 完成审批后，实例 A 查询到一致终态。

### 重启恢复

1. 使用实例 A 启动一个未完成 run（例如 `--async` 后进程退出）。
2. 重启实例 A 或使用实例 B 查询，run 被标记 `failed`，trace 包含 `crashed_recovered`。

### 故障降级与半写防护

1. 停止 PostgreSQL 后执行 `--store shared` 启动，必须被拒绝。
2. 运行中断开 PostgreSQL，发起受影响的写入，必须返回结构化错误。
3. 检查 `.numen-data` 与数据库，确认无本地替代写入、无半写状态。

## Completion Gate

- `go test ./...` 与 `go vet ./...` 通过。
- 真实 PostgreSQL 双实例一致性、重启恢复、故障防护验收全部完成。
- `$speckit-converge` 报告 `converged`。
