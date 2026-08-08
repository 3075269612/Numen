# 模型与语义记忆

## 模型配置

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
视觉模型使用同构 OpenAI-compatible 配置，例如 `vision.json.example`（通过
`VISION_API_KEY` 环境变量注入密钥）；本地调试时复制为 `vision.json`。图片附件通过
CLI `--attach` 或 REST multipart 在当轮随请求发送。

模型调用失败或超时以结构化 failed 终态结束，不自动重试，也不会破坏会话历史。
每次模型调用的 token、首字延迟与总延迟会进入 run 结果与 SSE done 事件。

## 语义记忆

长期记忆默认使用关键词召回与精确文本去重。配置 `semantic.json.example` 后，Numen
启用语义召回、融合排序、可选 rerank 与语义去重：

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

当语义服务缺失、无效、超时或被认证拒绝时，Numen 自动降级：召回退回关键词，去重退回
精确匹配，rerank 退回融合排序。主流程不会被阻塞，降级原因写入 trace。近似重复写入会
更新既有事实并保留原记忆 id；完全重复只增强置信度并追加来源。
