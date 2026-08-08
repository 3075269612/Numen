# CLI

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

## Run 语义

`run start` 默认等待运行到达终态并输出终态结果；`--async` 立即返回运行上下文。
`numen chat` 与 SSE 流共用同一个 ConversationLoop；`run interrupt` 在当前工具执行
完成后停止，`run resume` 创建新 run 并继承未完成工具调用。
`--enable-tools '<json>'` 提供 run 层工具启用列表；`--enablement <file>` 提供
user/session/run 三层启用列表配置文件。

在 PowerShell 中传入 JSON 时使用转义引号，例如：

```text
--tools '[{\"name\":\"write_file\",\"input\":{\"path\":\"out.md\",\"content\":\"hi\"}}]'
```

`--tools` JSON schema：

```json
{
  "tools": [
    {"name": "read_file", "input": {"path": "docs/a.txt"}},
    {"name": "write_file", "input": {"path": "out.md", "content": "..."}}
  ]
}
```

## 角色卡与风格

角色卡与风格条目按用户私有存储。角色卡可引用一个或多个风格条目；导入默认禁用，需显式
启用。对话、REST 与 SSE 在发起时按 `roleId` 解析已启用角色卡，并把角色设定、世界背景、
回复风格、示例对话与风格要求稳定写入系统提示前缀；缺少可用角色卡时回退默认 Numen 行为
并记录 trace。`context build` 支持 `--user` 与 `--role` 查看对应稳定提示。
