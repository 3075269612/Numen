# Quick Start

## 构建

```text
go build ./cmd/numen
```

测试（不依赖外部网络）：

```text
go test ./...
```

## 最小聊天

```text
./numen chat --session s1 --user u1 --message "你好"
```

## 启动本地服务

```text
./numen serve --addr 127.0.0.1:8787 --webui-config testdata/webui.json --reports-dir testdata/reports
```

浏览器入口使用 `testdata/webui.json` 中的本地访问令牌登录；真实模型与语义服务配置分别
参考 [model.md](model.md)。

## Docker 快速启动

```text
cp .env.example .env
docker compose up --build
```

容器内 `numen` 默认以共享持久化模式连接 `postgres` 服务，详见
[docker.md](docker.md)。
