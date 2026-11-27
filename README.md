# ffmpeg-mcp-gin

基于 **Gin** 的 FFmpeg 全场景 HTTP 能力服务 + **Go 版 MCP 薄适配层**（mark3labs/mcp-go）。

本仓库与 [`ffmpeg-mcp-fastapi`](https://gitee.com/mr_sunke_admin/ffmpeg-mcp-fastapi) 的能力层接口完全对齐，MCP 适配层零业务逻辑，仅做协议转发。两版可互换后端，MCP 客户端无需改动。

## 部署形态：一个进程、一个端口

**默认单进程模式**：MCP 的 Streamable HTTP 以 `/mcp` 路由内嵌到能力层的同一个 Gin engine，MCP 工具通过 `backend` 进程内直调 Service（零网络跳转）。因此一个云函数、一个端口（SCF Web 函数统一 9000）即可同时提供 HTTP API 与 MCP，无需部署两个函数。

```text
                ┌────────────── 单个云函数 / 单个 Gin engine :9000 ──────────────┐
  浏览器/CLI ──▶ /health、/api/v1/*  ──────────▶ Controller ──▶ Service ──▶ ffmpeg
  智能体 MCP ──▶ /mcp (Streamable HTTP) ──▶ MCPServer ──▶ tools ──▶ backend
                                                              │ 进程内直调（httptest recorder）
                                                              └──────────────▶ 同一个 engine 的 /api/v1/*
                └──────────────────────────────────────────────────────────────┘
```

`mcp-adapter-go/` 仍保留独立运行的 `main.go`（stdio / 独立 Streamable HTTP），供**本地调试**或**一套能力层服务多个独立 MCP 进程**的场景使用；两条路径共用同一套 `tools/register.go`，业务逻辑零重复。

## 目录结构

| 目录 | 说明 |
|---|---|
| `gin-service/` | 能力层 + 内嵌 MCP（`mcp/` 桥接包把 MCP handler 挂到同一 engine） |
| `mcp-adapter-go/` | MCP 适配层：backend（支持 HTTP 转发 / 进程内直调两种模式）、tools、resources、prompts、独立 `main.go` |

## 快速启动（单进程，推荐）

```bash
cd gin-service
go mod download            # 首次需联网；或用 GOTOOLCHAIN=auto go mod vendor 生成 vendor
go run .                   # /health、/api/v1/*、/mcp 全部在同一端口
```

- `MCP_ENABLED=0` 可关闭内嵌 MCP（退化为纯能力层）。
- `MCP_FULL_TOOLS=1` 暴露全部 15 个工具（默认 12 核心）。
- `MCP_PATH=/mcp` 自定义 MCP 端点路径。

独立模式（可选）：

```bash
cd mcp-adapter-go
go run . -transport stdio                         # 本地 stdio
go run . -transport streamable-http -full-tools   # 独立 Streamable HTTP，转发到 FFMPEG_API_BASE_URL
```

## 配置

- 能力层 + 内嵌 MCP：`gin-service/config/config.go`
  - 能力层：端口、存储后端、DB_BACKEND、PG_DSN、REDIS_ADDR、EXECUTOR 等
  - 内嵌 MCP：`MCP_ENABLED`、`MCP_FULL_TOOLS`、`MCP_PATH`
- 独立 MCP：`mcp-adapter-go/config/config.go`（`FFMPEG_API_BASE_URL` 指向能力层地址）

## 前置条件

- Go ≥ 1.25.5（mcp-go v1.6.0 的硬性要求；云函数部署用预编译二进制则不受此限制）
- 预装 `ffmpeg` / `ffprobe` 并加入 `PATH`；编码器按环境可用项选择（本沙箱使用 `libopenh264`，生产可用 `libx264`）
- `gin-service/go.mod` 通过 `replace mcp-adapter-go => ../mcp-adapter-go` 引用同仓适配层，构建时需保持两目录同级；`gin-service/vendor/`（约 231 MB）未入库
- 云函数 / 对象存储挂载、自定义域名、单函数部署说明见姊妹仓库 `ffmpeg-mcp-fastapi/docs/云函数部署与对象存储适配.md`（两版通用）
