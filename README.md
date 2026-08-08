# Numen

Numen 是采用 Spec-Driven Development（SDD）开发范式、使用 Spec Kit（spec-kit）管理的
通用 Agent Harness 后端。它已实现 Agent Harness 的 ETCLOVG 七层能力，提供可重复、
受控的 Agent 执行环境。

## 核心定位

- **SDD 与 Spec Kit**：每个 feature 从规格、方案、任务到验收都有可追踪工件，详见 [specs/README.md](specs/README.md)。
- **ETCLOVG 七层**：Execution、Tooling、Context、Lifecycle、Observability、Verification、Governance 均已落地，详见 [docs/architecture.md](docs/architecture.md)。
- **通用 Agent Harness**：多入口运行、安全边界、长期记忆、技能生命周期、可替换存储与可扩展工具。

## Spec-Kit 开发流程

Spec Kit 官方核心流程为 `Spec → Plan → Tasks → Implement`，前后由
`constitution`、`clarify`、`analyze`、`converge` 等门禁补齐，详见
[Spec Kit 官方文档](https://github.github.io/spec-kit/)。

```mermaid
flowchart TB
    subgraph CORE["核心流程"]
        direction TB
        A["speckit.constitution<br/>建立项目原则"]
        B["speckit.specify<br/>编写规格 spec.md"]
        D["speckit.plan<br/>技术方案 plan.md"]
        E["speckit.tasks<br/>拆解任务 tasks.md"]
        G["speckit.implement<br/>执行实现"]
        H["speckit.converge<br/>收敛与验收"]
        A --> B --> D --> E --> G --> H
    end

    subgraph OPT["可选门禁"]
        direction LR
        C["speckit.clarify<br/>澄清需求"]
        F["speckit.analyze<br/>交叉检查"]
        I["GitHub Issues"]
    end

    B -.-> C -.-> D
    E -.-> F -.-> G
    E -.-> I
    H -. "新需求 / 规格变更" .-> B

    style CORE fill:#eef7ff,stroke:#93c5fd
    style OPT fill:#fef6e0,stroke:#fcd34d
    classDef core fill:#eef7ff,stroke:#3b82f6,color:#0f2b4c;
    classDef optional fill:#fef6e0,stroke:#d97706,color:#5c3a00;
    classDef done fill:#e9f9ef,stroke:#16a34a,color:#14532d;
    class A,B,D,E,G,H core;
    class C,F optional;
    class H done;
```

## 项目架构

```mermaid
flowchart TB
    subgraph ENTRY["入口层"]
        direction LR
        CLI["CLI"]
        REST["REST / SSE"]
        WEB["Web UI"]
        IM["IM Gateway"]
        CLI --- REST
        REST --- WEB
        WEB --- IM
    end

    subgraph CORE["核心运行时"]
        direction LR
        RT["AgentRuntime / ConversationLoop"]
        RUN["Run / Skill / Eval"]
        RT --- RUN
    end

    subgraph CAP["能力层"]
        direction LR
        CTX["Context<br/>Memory"]
        TOOL["Tools<br/>MCP"]
        GOV["Governance<br/>Approval"]
        OBS["Trace<br/>Reports"]
        MODEL["Model<br/>Semantic"]
        CTX --- TOOL
        TOOL --- GOV
        GOV --- OBS
        OBS --- MODEL
    end

    subgraph PERSIST["存储"]
        direction LR
        MEM["Memory"]
        FILE["File"]
        PG["PostgreSQL"]
        MEM --- FILE
        FILE --- PG
    end

    ENTRY --> CORE
    CORE --> CAP
    CAP --> PERSIST

    style ENTRY fill:#eef2ff,stroke:#c7d2fe
    style CORE fill:#ecfeff,stroke:#a5f3fc
    style CAP fill:#f5f3ff,stroke:#ddd6fe
    style PERSIST fill:#f0fdf4,stroke:#bbf7d0
```

### Agent 执行流程

```mermaid
sequenceDiagram
    autonumber
    participant U as 用户
    participant H as AgentRuntime
    participant L as 对话循环
    participant M as 模型
    participant T as 工具 / 治理
    participant S as 存储 / Trace

    U->>H: 发送消息
    H->>L: 创建或续跑 run
    L->>M: 构建上下文并请求模型
    M-->>L: 回复 / tool_calls

    alt 需要调用工具
        L->>T: 风险判定 / 人工审批
        T->>S: 持久化执行结果与 trace
        T-->>L: 返回工具结果
        L->>M: 继续下一轮
    else 生成最终回复
        L->>S: 持久化消息与 run
        L-->>H: 返回最终响应
        H-->>U: 展示结果
    end
```

## 快速开始

```text
go build ./cmd/numen
go test ./...

./numen chat --session s1 --user u1 --message "你好"
./numen serve --addr 127.0.0.1:8787 --webui-config testdata/webui.json --reports-dir testdata/reports
```

完整上手步骤见 [docs/quickstart.md](docs/quickstart.md)。

## 仓库结构

| 路径 | 说明 |
|------|------|
| `cmd/numen` | CLI、HTTP、Web UI、IM 与应用装配入口 |
| `internal/core` | 领域模型、运行时契约与安全/治理核心 |
| `internal/adapter` | 存储、模型、工具、HTTP、WebUI、IM 等适配层 |
| `testdata` | 治理、WebUI、评测、文档与 MCP 测试夹具 |
| `docs` | 使用说明、部署与运行文档 |
| `specs` | SDD/Spec Kit 产物：规格、方案、任务、契约与验收 |
| `Dockerfile` / `docker-compose.yml` | 容器构建与共享持久化演示环境 |
| `Makefile` | 常用构建、测试、运行与 Docker 目标 |
| `.env.example` | 本地与容器环境变量模板 |
| `.github/workflows` | GitHub Actions CI |

## 文档

| 主题 | 文档 |
|------|------|
| ETCLOVG 七层架构 | [docs/architecture.md](docs/architecture.md) |
| 快速开始 | [docs/quickstart.md](docs/quickstart.md) |
| CLI | [docs/cli.md](docs/cli.md) |
| 模型与语义记忆 | [docs/model.md](docs/model.md) |
| HTTP、Web UI 与 IM | [docs/http.md](docs/http.md) |
| 工具与 MCP | [docs/tools.md](docs/tools.md) |
| 治理、沙箱与启用列表 | [docs/governance.md](docs/governance.md) |
| 存储与上下文 | [docs/storage-context.md](docs/storage-context.md) |
| 可观测、评测与技能生命周期 | [docs/observability-eval.md](docs/observability-eval.md) |
| Docker 部署 | [docs/docker.md](docs/docker.md) |
| SDD / Spec Kit 工件 | [specs/README.md](specs/README.md) |
| 完整文档索引 | [docs/README.md](docs/README.md) |

## 参考资料

- [Spec Kit 官方文档](https://github.github.io/spec-kit/)
- [Spec Kit 源码与使用说明](https://github.com/github/spec-kit)
- [Agent Harness Engineering: A Survey（ETCLOVG 说明）](https://picrew.github.io/LLM-Harness/)
