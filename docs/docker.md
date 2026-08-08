# Docker 部署

Numen 提供官方 Dockerfile 与 docker-compose，可一键启动共享持久化演示环境：
`numen` 服务 + `postgres` 服务。

## 前置条件

- Docker Engine 或 Docker Desktop 已启动。
- 可拉取 `golang:1.22-alpine`、`alpine:3.20` 与 `postgres:16` 镜像。

## 快速启动

```text
cp .env.example .env
docker compose up --build
```

打开 `http://127.0.0.1:8787`，使用 `testdata/webui.json` 中的本地访问令牌登录。

等价命令：

```text
make docker-up
```

## 共享持久化

compose 中 `numen` 服务默认以 `--store shared` 启动，PostgreSQL 通过服务名
`postgres` 连接，数据库、用户与密码默认均为 `numen`。

本地 CLI 需要连接宿主机端口时使用：

```text
./numen sessions list --user u1 --store shared \
  --db-url "postgres://numen:numen@127.0.0.1:5433/numen?sslmode=disable"
```

## 配置

复制 `.env.example` 为 `.env` 后可覆盖：

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `POSTGRES_USER` | `numen` | PostgreSQL 用户 |
| `POSTGRES_PASSWORD` | `numen` | PostgreSQL 密码 |
| `POSTGRES_DB` | `numen` | PostgreSQL 数据库名 |
| `POSTGRES_PORT` | `5433` | 宿主机 PostgreSQL 端口 |
| `NUMEN_PORT` | `8787` | 宿主机 Numen HTTP 端口 |
| `NUMEN_DB_URL` | 由 `POSTGRES_USER`、`POSTGRES_PASSWORD`、`POSTGRES_DB` 推导 | 容器内共享存储 DSN；显式设置时优先生效 |

自定义 `POSTGRES_USER`、`POSTGRES_PASSWORD` 或 `POSTGRES_DB` 时，容器内的
`NUMEN_DB_URL` 会自动跟随。若密码包含 `@`、`:`、`/` 等 URL 特殊字符，请显式设置
完整 URL 编码后的 `NUMEN_DB_URL`。

## 数据与镜像

- `numen-pgdata`：PostgreSQL 数据卷，容器重建后数据保留。
- `numen-reports`：评测报告卷。
- 镜像不包含 `model.json`、`semantic.json`、`vision.json` 等本地凭据文件；需要真实
  模型或语义服务时，通过环境变量或挂载只读配置注入。

## 停止与清理

```text
docker compose down
docker compose down -v   # 同时删除数据卷
```

## 镜像构建

```text
docker build -t numen:local .
make docker-build
```
