# HTTP、Web UI 与 IM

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

`numen serve` 在 `/` 提供内嵌浏览器入口：使用 `webui.json` 中的本地访问令牌登录后，
可创建/切换会话与角色、发送消息、查看流式回复、工具调用、记忆、技能、审批与 trace。
`/v1/ui/*` 路由统一要求 Bearer token，并把请求身份绑定到令牌对应用户。

```text
numen serve --addr 127.0.0.1:8787 --webui-config testdata/webui.json --reports-dir testdata/reports
```

运维白名单由治理配置中的 `operatorUsers` 控制；非运维用户访问评测报告、工具执行记录
或治理配置会返回 `OPERATOR_REQUIRED`。

## Local IM Gateway

`numen serve` 同时提供 `/im/v1/*` 本地 IM 网关与 `/im-test` 测试客户端：测试客户端
发起绑定码，确认绑定后即可通过 IM 发送消息并接收 Agent 回复。IM 消息与浏览器、CLI、
REST 共用同一个 `AgentRuntime`，高风险操作进入同一审批队列。

```text
POST /im/v1/bind/start {"accountId":"im-alice","userId":"alice"}
POST /im/v1/bind/confirm {"accountId":"im-alice","code":"<code>"}
POST /im/v1/send {"accountId":"im-alice","content":"你好"}
```

IM 支持 `/session <sessionId>` 与 `/role <roleId>` 简单命令切换会话或角色。
