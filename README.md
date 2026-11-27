# ffmpeg-mcp-gin

基于 **Gin** 的 FFmpeg 全场景 HTTP 能力服务 + **Go 版 MCP 薄适配层**（mark3labs/mcp-go）。

本仓库与 [`ffmpeg-mcp-fastapi`](https://gitee.com/mr_sunke_admin/ffmpeg-mcp-fastapi) 的能力层接口完全对齐，MCP 适配层零业务逻辑，仅做协议转发。两版可互换后端，MCP 客户端无需改动。

## 目录结构

| 目录 | 说明 |
|---|---|
| `gin-service/` | 能力层：Gin + `registry` 组合根、`database/sql` + sqlite/pg/pg+redis 三后端、Local/Queue Worker 执行器、COS/OSS/本地存储适配 |
| `mcp-adapter-go/` | MCP 适配层：stdio / Streamable HTTP 传输，15 个工具（默认 12 核心）、resources、prompts、长任务 `task_id + poll` |

## 能力接口

`probe`、`quality-check`、`transcode`、`cut`、`concat`、`thumbnail`、`scale`、`overlay`、`subtitle`、`audio`、`gif`、`filter`，以及 `tasks` 的 list/get/cancel/download。

## 快速启动

```bash
# 1) 能力层（默认 http://:8080）
cd gin-service
go mod download
go run .

# 2) MCP 适配器（另开终端）
cd mcp-adapter-go
go run . -transport stdio                    # stdio（默认）
go run . -transport streamable-http -full-tools   # Streamable HTTP，全量工具
```

`mcp-adapter-go/` 已携带 `vendor/`（2.4 MB）以支持离线构建；`gin-service/vendor/`（约 230 MB，主要是 modernc.org/sqlite）未入库，需要离线构建时执行 `go mod vendor`。

## 配置

- 能力层：`gin-service/config/config.go`（端口、存储后端、DB_URL、REDIS_ADDR 等）
- MCP 适配器：`mcp-adapter-go/config/config.go`（`BACKEND_BASE_URL` 指向能力层地址、`MCP_PATH`、`FULL_TOOLS`）

## 前置条件

- 预装 `ffmpeg` / `ffprobe` 并加入 `PATH`；编码器按环境可用项选择（本沙箱使用 `libopenh264`，生产可用 `libx264`）
- 云函数 / 对象存储挂载与自定义域名适配说明见姊妹仓库 `ffmpeg-mcp-fastapi/docs/云函数部署与对象存储适配.md`（两版通用）
