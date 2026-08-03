# Numen

Numen 是使用 Go 编写的通用 Agent Harness 后端，提供可重复、受控的 Agent 执行环境：
运行上下文、取消与超时、文件沙箱、工具失败隔离、人工审批，以及无数据库的内存/文件
存储降级。本仓库不含简历、岗位、求职等业务功能。

## Build

```text
go build ./cmd/numen
```

测试（不依赖外部网络）：

```text
go test ./...
```

## CLI

CLI 默认使用文件存储（`.numen-data/`），一次命令即一次进程，运行记录可跨命令查询。

```text
numen run start --session s1 --user u1 [--timeout 5m] [--tool-timeout 30s] [--tools '<json>'] [--async] [--store memory|file] [--data-dir <dir>] [--base-dir <dir>]
numen run status <runId>
numen run cancel <runId>
numen run traces <runId>
numen trace get <traceId>
numen approval list [--status pending]
numen approval approve <approvalId> --by <userId>
numen approval reject <approvalId> --by <userId>
```

`run start` 默认等待运行到达终态并输出终态结果；`--async` 立即返回运行上下文。
在 PowerShell 中传入 JSON 时使用转义引号，例如
`--tools '[{\"name\":\"write_file\",\"input\":{\"path\":\"out.md\",\"content\":\"hi\"}}]'`。

`--tools` JSON schema：

```json
{
  "tools": [
    {"name": "read_file", "input": {"path": "docs/a.txt"}},
    {"name": "write_file", "input": {"path": "out.md", "content": "..."}}
  ]
}
```

## HTTP Service

```text
numen serve --addr 127.0.0.1:8787 --base-dir <workspace> [--store memory|file] [--data-dir <dir>] [--max-read-bytes 10485760] [--max-write-bytes 10485760] [--allowed-encodings UTF-8] [--write-formats txt,md,csv,json]
```

默认仅绑定 `127.0.0.1`。

| Method | Path | Description |
|--------|------|-------------|
| POST | `/v1/runs` | 发起运行 |
| GET | `/v1/runs/{runId}` | 查询状态（含 storageMode/recovery） |
| POST | `/v1/runs/{runId}/cancel` | 取消运行 |
| GET | `/v1/runs/{runId}/traces` | 查询运行 trace |
| GET | `/v1/traces/{traceId}` | 查询单条 trace |
| GET | `/v1/approvals?status=pending` | 查询审批项 |
| POST | `/v1/approvals/{approvalId}/approve` | 审批通过 |
| POST | `/v1/approvals/{approvalId}/reject` | 审批拒绝 |

## File Sandbox

- 所有文件工具只在配置的 `baseDir` 内工作。
- 拒绝 `../`、绝对路径、符号链接/目录联接逃逸，并返回结构化 `denied`。
- 默认读取/写入上限 10 MB，恰好等于限制允许；默认编码 UTF-8。
- 可写格式白名单：`txt`、`md`、`csv`、`json`；docx/xlsx 等格式未实现前拒绝。
- 每次权限判断产生 trace。

## Tool Execution

- 每个工具调用是独立可失败单元：崩溃、超时或错误只产生该调用的结构化结果。
- 高风险工具（`document_write`）执行前必须通过人工审批。
- 工具结果包含 `errorKind`、`code`、`message`、`traceId`。

## Storage

- `memory`：进程内存储，当前进程完整可用。
- `file`：JSON 文件存储，跨进程/重启可恢复。
- 无数据库依赖；PostgreSQL 仅接口预留。
