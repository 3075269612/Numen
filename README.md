# Numen

[![Go Version](https://img.shields.io/badge/Go-1.22+-blue)](https://go.dev/dl/)
[![License](https://img.shields.io/badge/License-MIT-green)](LICENSE)

Numen 是使用 Go 编写的通用 Agent Harness 后端，提供可重复、受控的 Agent 执行环境：
运行上下文、取消与超时、文件沙箱、工具失败隔离、人工审批，以及无数据库的内存/文件
存储降级。本仓库不含外部人事业务功能。

## 功能特性

- 多入口运行：CLI、REST/SSE、浏览器 Web UI 与本地 IM 网关共享同一套 Agent 运行时。
- 可观测闭环：类型化 trace、工具执行记录、评测报告与运维页面。
- 安全边界：文件沙箱、风险分级、人工审批、治理白名单与跨入口身份一致。
- 长期记忆：关键词与语义检索、融合排序、去重与来源追踪。
- 技能生命周期：草稿、启用、补丁、归档、固定与后台复盘。
- 可替换存储：内存、文件与 PostgreSQL 共享持久化三种模式。
- 可扩展工具：内置工具、外部 MCP stdio 服务、文档与多模态附件。

## 快速开始

```text
go build ./cmd/numen
go test ./...

./numen chat --session s1 --user u1 --message "你好"
./numen serve --addr 127.0.0.1:8787 --webui-config testdata/webui.json --reports-dir testdata/reports
```

浏览器入口使用 `testdata/webui.json` 中的本地访问令牌登录；真实模型与语义服务配置分别参考
`model.json.example` 与 `semantic.json.example`，密钥通过环境变量注入，避免提交到仓库。

## 仓库结构

| 路径 | 说明 |
|------|------|
| `cmd/numen` | CLI、HTTP、Web UI、IM 与应用装配入口 |
| `internal/core` | 领域模型、运行时契约与安全/治理核心 |
| `internal/adapter` | 存储、模型、工具、HTTP、WebUI、IM 等适配层 |
| `testdata` | 治理、WebUI、评测、文档与 MCP 测试夹具 |
| `.github/workflows` | GitHub Actions CI |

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
numen chat --session s1 --user u1 --message "你好" [--instructions "<text>"] [--max-model-calls 30] [--max-tool-calls 100]
numen run start --session s1 --user u1 [--timeout 5m] [--tool-timeout 30s] [--tools '<json>'] [--async] [--review-enabled true|false] [--store memory|file|shared] [--data-dir <dir>] [--db-url <postgresql://DSN>] [--base-dir <dir>]
numen run status <runId>
numen run interrupt <runId>
numen run cancel <runId>
numen run resume <runId> [--instructions "<text>"]
numen run traces <runId>
numen run traces <runId> --page 1 --page-size 100
numen trace get <traceId>
numen traces session <sessionId> [--page 1] [--page-size 100]
numen approval list [--status pending]
numen approval approve <approvalId> --by <userId>
numen approval reject <approvalId> --by <userId>
numen tools list [--user <userId>] [--session <sessionId>] [--run <runId>] [--enablement <file>]
numen tools executions --run <runId> [--session <sessionId>] [--tool <name>] [--call <callId>]
numen tools executions --run <runId> --page 1 --page-size 100
numen artifact get <artifactId>
numen sessions show <sessionId>
numen sessions messages <sessionId>
numen sessions list --user <userId>
numen context build --session <sessionId> [--instructions "<text>"]
numen context compress --session <sessionId> --input-tokens <n>
numen context checkpoints --session <sessionId>
numen context checkpoint get <checkpointId>
numen roles import --user <userId> --file <path>
numen roles list --user <userId>
numen roles show --user <userId> --role <roleId>
numen roles enable --user <userId> --role <roleId>
numen roles disable --user <userId> --role <roleId>
numen styles import --user <userId> --file <path>
numen styles list --user <userId>
numen styles show --user <userId> --style <styleId>
numen styles enable --user <userId> --style <styleId>
numen styles disable --user <userId> --style <styleId>
numen memory write --user <userId> --role <roleId> --category <category> --content "<text>"
numen memory read --user <userId> --role <roleId> --category <category> --id <memoryId>
numen memory archive --user <userId> --id <memoryId>
numen memory search --user <userId> --role <roleId> --query "<text>"
numen skills index
numen skills view <skillId>
numen skills stats [skillId]
numen skills similar [--threshold 0.75]
numen skills enable <skillId> --source-trace <traceId> --user <userId> --session <sessionId> --role <roleId>
numen skills patch <skillId> --source-trace <traceId> --user <userId> --session <sessionId> --role <roleId> --body-file <path>
numen skills archive <skillId> --source-trace <traceId> --user <userId> --session <sessionId> --role <roleId>
numen skills pin <skillId> --source-trace <traceId> --user <userId> --session <sessionId> --role <roleId>
numen skills unpin <skillId> --source-trace <traceId> --user <userId> --session <sessionId> --role <roleId>
numen reviews list --run <runId>
```

`run start` 默认等待运行到达终态并输出终态结果；`--async` 立即返回运行上下文。
`numen chat` 与 SSE 流共用同一个 ConversationLoop；`run interrupt` 在当前工具执行
完成后停止，`run resume` 创建新 run 并继承未完成工具调用。
`--enable-tools '<json>'` 提供 run 层工具启用列表；`--enablement <file>` 提供
user/session/run 三层启用列表配置文件。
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

角色卡与风格条目按用户私有存储。角色卡可引用一个或多个风格条目；导入默认禁用，需显式启用。对话、REST 与 SSE 在发起时按 `roleId` 解析已启用角色卡，并把角色设定、世界背景、回复风格、示例对话与风格要求稳定写入系统提示前缀；缺少可用角色卡时回退默认 Numen 行为并记录 trace。`context build` 支持 `--user` 与 `--role` 查看对应稳定提示。

## Background Review & Skill Lifecycle

## Model Configuration

后台复盘默认使用保守触发策略：工具调用数达到 3 次、模型调用轮数达到 8 次，或用户消息命中显式信号词时才创建复盘。`--review-config <file>` 可覆盖阈值、信号词与置信度；示例见 `review.json`。

显式信号触发的复盘记忆写入置信度为 90，推断触发为 80，并可在复盘记录中通过 `triggerKind` 区分。

技能生命周期写入必须携带 `--source-trace` 与完整身份：启用要求来源精确匹配草稿，补丁、归档、固定、取消固定要求来源属于该技能来源历史。模型工具 `skills_manage` 不提供生命周期写入权限。

技能统计通过 `numen skills stats [skillId]` 查询使用次数、最近使用、固定状态与来源；`numen skills similar` 返回只读的归档/合并建议，不自动修改技能。

默认使用本地确定性模型（`deterministic`），无需外部网络，可离线完成 calculator
工具调用闭环。需要接入真实模型时使用 OpenAI-compatible 服务：

```text
numen chat --session s1 --user u1 --message "请计算 1+2" --model openai --model-config model.json.example
numen serve --addr 127.0.0.1:8787 --model openai --model-config model.json.example
```

`model.json.example` 示例：

```json
{
  "provider": "openai",
  "baseURL": "https://api.openai.com/v1",
  "model": "gpt-4o-mini",
  "apiKeyEnv": "OPENAI_API_KEY",
  "timeout": "60s",
  "maxTokens": 1024,
  "temperature": 0.2
}
```

`apiKeyEnv` 优先于 `apiKey`；两者都为空时允许匿名请求（本地 Ollama 等场景）。
视觉模型使用同构 OpenAI-compatible 配置，例如 `Numen/vision.json`（通过 `VISION_API_KEY` 环境变量注入密钥）；图片附件通过 CLI `--attach` 或 REST multipart 在当轮随请求发送。
模型调用失败或超时以结构化 failed 终态结束，不自动重试，也不会破坏会话历史。
每次模型调用的 token、首字延迟与总延迟会进入 run 结果与 SSE done 事件。

## Governance & Security

治理默认开启：工具风险等级只放行到 MEDIUM，HIGH/CRITICAL 默认拒绝，并写入
`PERMISSION_DENIED` trace 与 DENIED 执行记录。审批门控默认关闭，开启后仅配置的
审批人可以放行高风险调用。

```text
numen chat --session s1 --user u1 --role assistant --message "你好" [--governance governance.json]
numen run start --session s1 --user u1 --role assistant [--governance governance.json]
numen serve --addr 127.0.0.1:8787 --governance governance.json
numen approval approve <approvalId> --by admin
numen automation apply --source-trace <traceId> --user u1 --session s1 --role assistant --memory-writes '[{"category":"EVENT","content":"ok"}]'
```

治理配置样例见 `testdata/governance.json`；文件沙箱、记忆分类禁写、技能来源信任链、
自动化白名单与审计门均由此配置驱动。

竞态验证：`go test -race` 依赖 cgo；在支持 cgo 的 CI 上运行
`CGO_ENABLED=1 go test -race ./...` 覆盖治理并发路径。

## Semantic Memory

Long-term memory defaults to keyword recall and exact-text dedupe. With `semantic.json.example` configured, Numen enables semantic recall, fused ranking, optional rerank, and semantic dedupe:

```json
{
  "provider": "openai",
  "baseURL": "https://api.example.com/v1",
  "embeddingModel": "text-embedding-3-small",
  "rerankModel": "rerank-model",
  "apiKeyEnv": "SEMANTIC_API_KEY",
  "timeout": "30s",
  "nearThreshold": 0.97,
  "topK": 10
}
```

```text
numen memory write --user u1 --role default --category PREFERENCE --content "..." --semantic-config semantic.json.example
numen memory search --user u1 --role default --query "..." --semantic-config semantic.json.example
numen chat --session s1 --user u1 --message "..." --model openai --model-config model.json.example --semantic-config semantic.json.example
numen serve --addr 127.0.0.1:8787 --semantic-config semantic.json.example
```

When the semantic service is missing, invalid, timing out, or rejected by auth, Numen degrades automatically: recall falls back to keywords, dedupe falls back to exact matching, and rerank falls back to fused order. The main flow is never blocked and fallback reasons are written to trace. Near-duplicate writes update the existing fact and keep the original memory id; exact duplicates only strengthen confidence and append the source.

## Evaluation

Evaluation runs golden cases against a live Agent as a black box, using `POST /v1/chat/stream` by default.

```text
numen eval validate --cases <cases.json>
numen eval run --cases <cases.json> --out eval-report.json --base-url http://127.0.0.1:8787
numen eval diff --baseline <base.json> --current <current.json> --out eval-diff.json
```

Reports include 12+1 metrics, the seven-layer completeness matrix, version/configuration snapshots, and an optional baseline diff. Real MCP execution success is `not_applicable` when MCP is disabled.

## HTTP Service

```text
numen serve --addr 127.0.0.1:8787 --base-dir <workspace> [--store memory|file|shared] [--data-dir <dir>] [--db-url <postgresql://DSN>] [--max-read-bytes 10485760] [--max-write-bytes 10485760] [--allowed-encodings UTF-8] [--write-formats txt,md,csv,json]
numen serve --webui-config testdata/webui.json --reports-dir testdata/reports
```

默认仅绑定 `127.0.0.1`。

| Method | Path | Description |
|--------|------|-------------|
| POST | `/v1/chat` | 发起普通聊天 |
| POST | `/v1/chat/stream` | 订阅 SSE 聊天流 |
| POST | `/v1/runs` | 发起运行 |
| GET | `/v1/runs/{runId}` | 查询状态（含 storageMode/recovery） |
| POST | `/v1/runs/{runId}/interrupt` | 请求在安全点中断 |
| POST | `/v1/runs/{runId}/cancel` | 取消运行 |
| POST | `/v1/runs/{runId}/resume` | 创建续跑 run |
| GET | `/v1/runs/{runId}/traces` | 查询运行 trace |
| GET | `/v1/sessions/{sessionId}/traces` | 查询会话跨 run trace |
| GET | `/v1/traces/{traceId}` | 查询单条 trace |
| GET | `/v1/approvals?status=pending` | 查询审批项 |
| POST | `/v1/approvals/{approvalId}/approve` | 审批通过 |
| POST | `/v1/approvals/{approvalId}/reject` | 审批拒绝 |
| GET | `/v1/tools` | 查询模型可见工具 schema（支持 userId/sessionId/runId/enableTools） |
| GET | `/v1/tool-executions` | 查询工具执行记录 |
| GET | `/v1/artifacts/{artifactId}` | 获取外置 artifact |
| GET | `/v1/sessions?userId=` | 按用户检索会话 |
| POST | `/v1/auth/login` | 浏览器访问令牌登录 |
| GET | `/v1/ui/me` | 当前浏览器用户 |
| POST | `/v1/ui/sessions` | 浏览器创建会话 |
| POST | `/v1/ui/chat/stream` | 浏览器 SSE 聊天 |
| GET | `/v1/ui/approvals` | 浏览器审批列表 |
| GET | `/v1/ui/eval-reports` | 运维评测报告（仅运维） |
| GET | `/v1/ui/governance` | 运维治理配置（仅运维） |
| POST | `/im/v1/bind/start` | 本地 IM 发起扫码绑定 |
| POST | `/im/v1/send` | 本地 IM 发送消息 |

## Web UI

`numen serve` 在 `/` 提供内嵌浏览器入口：使用 `webui.json` 中的本地访问令牌登录后，可创建/切换会话与角色、发送消息、查看流式回复、工具调用、记忆、技能、审批与 trace。`/v1/ui/*` 路由统一要求 Bearer token，并把请求身份绑定到令牌对应用户。

```text
numen serve --addr 127.0.0.1:8787 --webui-config testdata/webui.json --reports-dir testdata/reports
```

运维白名单由治理配置中的 `operatorUsers` 控制；非运维用户访问评测报告、工具执行记录或治理配置会返回 `OPERATOR_REQUIRED`。

## Local IM Gateway

`numen serve` 同时提供 `/im/v1/*` 本地 IM 网关与 `/im-test` 测试客户端：测试客户端发起绑定码，确认绑定后即可通过 IM 发送消息并接收 Agent 回复。IM 消息与浏览器、CLI、REST 共用同一个 `AgentRuntime`，高风险操作进入同一审批队列。

```text
POST /im/v1/bind/start {"accountId":"im-alice","userId":"alice"}
POST /im/v1/bind/confirm {"accountId":"im-alice","code":"<code>"}
POST /im/v1/send {"accountId":"im-alice","content":"你好"}
```

IM 支持 `/session <sessionId>` 与 `/role <roleId>` 简单命令切换会话或角色。

## Unified Tool Interface

所有工具通过同一套定义注册和暴露：名称、描述、JSON input schema、风险等级；系统内部
统一走注册表、分发器与执行记录。模型可见工具列表：

```text
calculator, document_list, document_read, document_write, file_read,
file_write, memory_recall, memory_write, note, skills_list, skills_manage,
skills_view, todo, web_fetch
```

`read_file`/`write_file` 作为向后兼容别名仅用于分发，不进入模型可见列表。工具结果
统一区分 `SUCCESS`、`ERROR`、`DENIED`；超过预算的结果外置为 artifact，模型只收到
受控预览与 `artifact:<id>` 引用。工具执行记录可按 run、会话、工具名或调用标识查询。
每条工具执行记录保存完整入参、模型可见内容、错误与开始/结束时间，并支持分页。

## Observability

- 每次 run 产生类型化 trace 事件，包含 runId、sessionId、step、eventType、payload
  与 timestamp，可分别按 run 或 session 分页查询。
- 模型调用记录累计 input/output token、首 token 延迟、总延迟；run 结果返回
  `usage` 与 `reliability`（模型调用数、工具成功/失败/拒绝数、run 耗时）。
- SSE 流在 trace 持久化后立即推送 `trace` 事件；`done` 事件携带与 `POST /v1/chat`
  一致的 `usage` 与 `reliability`。
- trace 或工具执行记录写入失败时，run 以 `failed` 结束并返回结构化错误。
- MCP 注册、发现失败、调用、拒绝、失败、重连均产生可查询 trace；不单独采集 MCP 请求级指标。

## Enablement

启用列表配置文件（`--enablement` 指定）：

```json
{
  "user": {"u1": ["calculator", "note", "file_read"]},
  "session": {"s1": ["calculator", "file_read"]},
  "run": {}
}
```

三层取交集，空层不限制；被禁用工具不可见，直接调用返回结构化 `TOOL_DISABLED`。
每次工具调用、权限判定与外置均产生 trace 并写入执行记录。

## MCP (Stdio)

MCP 已支持真实 stdio 传输：运维通过 `--mcp-config <json>` 配置一个或多个外部服务，启动时
连接服务、发现工具、规范化命名并注册进统一工具列表。MCP 工具与内置工具共用权限、审批、
trace、执行记录与 artifact 外置路径；单服务崩溃、超时或调用失败时自动重连并重试一次，
发现失败不会终止主进程。HTTP 传输仍保留为后续阶段。

示例配置 `mcp.json`：

```json
{
  "servers": [
    {
      "serverId": "demo",
      "enabled": true,
      "transportType": "stdio",
      "command": "python",
      "args": ["testdata/mcp/echo_mcp_server.py"],
      "env": ["NUMEN_MCP_FAIL_ONCE_STATE=.quickstart-013/fail-once.marker"],
      "prefix": "mcp_demo_",
      "toolRiskLevel": "medium",
      "timeout": "10s"
    }
  ]
}
```

使用方式：

```text
numen tools list --mcp-config mcp.json
numen run start --session s1 --user u1 --mcp-config mcp.json --tools '[{"name":"mcp_demo_echo","input":{"message":"hi"}}]'
numen serve --addr 127.0.0.1:8787 --mcp-config mcp.json
numen traces all
```

新增 trace 事件：`MCP_DISCOVERY_FAILED`、`MCP_RECONNECTED`、`MCP_CALL_RETRIED`；
注册成功/失败沿用 `MCP_BRIDGE_REGISTERED`/`MCP_BRIDGE_REGISTRATION_FAILED`。

## File Sandbox

- 所有文件工具只在配置的 `baseDir` 内工作。
- 拒绝 `../`、绝对路径、符号链接/目录联接逃逸，并返回结构化 `denied`。
- 默认读取/写入上限 10 MB，恰好等于限制允许；默认编码 UTF-8。
- 可写文本格式白名单：`txt`、`md`、`csv`、`json`；文档读写格式白名单：`txt`、`md`、`csv`、`json`、`docx`、`xlsx`。
- 图片附件 MIME 白名单默认：`image/png`、`image/jpeg`、`image/webp`、`image/gif`；附件大小上限默认与读取上限一致。
- 每次权限判断产生 trace。

## Tool Execution

- 每个工具调用是独立可失败单元：崩溃、超时或错误只产生该调用的结构化结果。
- 高风险工具（`document_write`）执行前必须通过人工审批。
- 工具结果包含 `errorKind`、`code`、`message`、`traceId`。

## Storage

- `memory`：进程内存储，当前进程完整可用。
- `file`：JSON 文件存储，跨进程/重启可恢复。
- `shared`：PostgreSQL 共享存储，多实例共享同一会话、运行、trace、工具执行、记忆与语义索引、技能/复盘与审批状态；使用 `--store shared --db-url <postgresql://DSN>` 或 `NUMEN_DB_URL` 激活。
- 共享模式启动时校验连接与 schema，失败即拒绝启动；运行中存储错误让操作失败关闭，不静默切换到本地文件。
- 共享模式覆盖会话/消息、运行、trace、工具执行记录、记忆与语义索引、技能/复盘、审批；artifact、角色/风格、上下文 checkpoint、IM 绑定/消息与 webui token 保持本地。

## Context & Memory

- 会话消息按 `data-dir/sessions/<sessionId>.jsonl` 追加保存，原始历史不被压缩改写。
- 每次 run 的 assistant 工具调用与 tool 结果会自动写入所属会话历史。
- 压缩 checkpoint 保存在 `data-dir/context/<sessionId>/checkpoints/`，摘要可查询。
- 长期记忆以 Markdown 文件为事实源，布局为
  `data-dir/memory/<userId>/<roleId>/<category>.md`，支持逻辑归档、关键词检索与
  来源追踪。
- 角色卡与风格条目布局为 `data-dir/roles/<userId>/<roleId>.json` 与
  `data-dir/styles/<userId>/<styleId>.json`；`--store memory` 提供等价内存行为。
- 技能只向 Prompt 注入索引；完整 SKILL.md 通过 skills_view 按需加载。后台复盘仅在
  工具调用达到门槛、模型轮数达到门槛或显式信号命中时执行，复盘产生的技能默认进入草稿/禁用状态。
- 附件仅当轮随请求发送，不持久化附件本体；历史消息只保留附件元数据（id/kind/ref/sizeBytes/mimeType），重启与 `run resume` 不恢复附件本体。
- 本仓库不包含外部人事业务场景。

## 贡献与许可证

欢迎提交 issue 与 pull request。开发、分支与提交约定见 [CONTRIBUTING.md](CONTRIBUTING.md)，安全报告流程见 [SECURITY.md](SECURITY.md)，社区行为准则见 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

Numen 使用 [MIT License](LICENSE)。
