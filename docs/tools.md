# 工具与 MCP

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

## MCP (Stdio)

MCP 已支持真实 stdio 传输：运维通过 `--mcp-config <json>` 配置一个或多个外部服务，
启动时连接服务、发现工具、规范化命名并注册进统一工具列表。MCP 工具与内置工具共用
权限、审批、trace、执行记录与 artifact 外置路径；单服务崩溃、超时或调用失败时自动
重连并重试一次，发现失败不会终止主进程。HTTP 传输仍保留为后续阶段。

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
