// Package tools 注册 MCP 原语：Tools / Resources / Prompts。
// 全部通过 backend.Client 转发给能力层，零业务逻辑。
package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"mcp-adapter-go/backend"
)

// RegisterAll 注册所有工具/资源/提示。fullTools=false 时只注册 12 个核心工具。
func RegisterAll(s *server.MCPServer, b *backend.Client, fullTools bool) error {
	registerTools(s, b, fullTools)
	registerResources(s, b)
	registerPrompts(s)
	return nil
}

// forward 统一转发：把后端 JSON 转成 MCP 文本结果。
func forward(ctx context.Context, b *backend.Client, fn func(*backend.Client) ([]byte, error)) (*mcp.CallToolResult, error) {
	data, err := fn(b)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(string(data)), nil
}

func registerTools(s *server.MCPServer, b *backend.Client, full bool) {
	// probe（同步）
	s.AddTool(
		mcp.NewTool("probe", mcp.WithDescription("探测视频/音频信息（时长/帧率/编码/分辨率），编辑前先调用"),
			mcp.WithString("path", mcp.Required(), mcp.Description("输入文件路径（能力服务白名单内）"))),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			path, _ := req.RequireString("path")
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("probe", map[string]string{"path": path})
			})
		},
	)

	// transcode
	s.AddTool(
		mcp.NewTool("transcode", mcp.WithDescription("转码：格式/编码/码率/分辨率。返回 task_id，需 task_status 轮询"),
			mcp.WithString("input", mcp.Required(), mcp.Description("输入文件")),
			mcp.WithString("format", mcp.DefaultString("mp4")),
			mcp.WithString("video_codec", mcp.DefaultString("libx264")),
			mcp.WithString("audio_codec", mcp.DefaultString("aac")),
			mcp.WithNumber("crf", mcp.Description("CRF 质量，0 表示默认")),
			mcp.WithString("resolution", mcp.Description("如 1280x720")),
			mcp.WithNumber("fps")),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("transcode", map[string]interface{}{
					"input": req.GetString("input", ""), "format": req.GetString("format", "mp4"),
					"video_codec": req.GetString("video_codec", "libx264"),
					"audio_codec": req.GetString("audio_codec", "aac"),
					"crf": req.GetInt("crf", 0), "resolution": req.GetString("resolution", ""),
					"fps": req.GetInt("fps", 0),
				})
			})
		},
	)

	// cut
	s.AddTool(
		mcp.NewTool("cut", mcp.WithDescription("按时间裁剪片段，start/end/duration 支持 HH:MM:SS 或秒。返回 task_id"),
			mcp.WithString("input", mcp.Required()),
			mcp.WithString("start"), mcp.WithString("end"), mcp.WithString("duration"),
			mcp.WithBoolean("precise")),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("cut", map[string]interface{}{
					"input": req.GetString("input", ""), "start": req.GetString("start", ""),
					"end": req.GetString("end", ""), "duration": req.GetString("duration", ""),
					"precise": req.GetBool("precise", false),
				})
			})
		},
	)

	// concat
	s.AddTool(
		mcp.NewTool("concat", mcp.WithDescription("拼接至少 2 个视频。返回 task_id"),
			mcp.WithString("inputs", mcp.Required(), mcp.Description("JSON 数组字符串，如 [\"a.mp4\",\"b.mp4\"]")),
			mcp.WithBoolean("reencode")),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			raw := req.GetString("inputs", "[]")
			var inputs []string
			if err := json.Unmarshal([]byte(raw), &inputs); err != nil {
				return mcp.NewToolResultError("inputs 必须是 JSON 字符串数组"), nil
			}
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("concat", map[string]interface{}{
					"inputs": inputs, "reencode": req.GetBool("reencode", false),
				})
			})
		},
	)

	// thumbnail
	s.AddTool(
		mcp.NewTool("thumbnail", mcp.WithDescription("抽取缩略图/单帧。返回 task_id"),
			mcp.WithString("input", mcp.Required()),
			mcp.WithString("time", mcp.DefaultString("0")),
			mcp.WithNumber("width"), mcp.WithString("format", mcp.DefaultString("jpg"))),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("thumbnail", map[string]interface{}{
					"input": req.GetString("input", ""), "time": req.GetString("time", "0"),
					"width": req.GetInt("width", 0), "format": req.GetString("format", "jpg"),
				})
			})
		},
	)

	// scale
	s.AddTool(
		mcp.NewTool("scale", mcp.WithDescription("缩放视频尺寸，fit 支持 contain/cover/stretch。返回 task_id"),
			mcp.WithString("input", mcp.Required()),
			mcp.WithNumber("width", mcp.Required()), mcp.WithNumber("height", mcp.Required()),
			mcp.WithString("fit")),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("scale", map[string]interface{}{
					"input": req.GetString("input", ""), "width": req.GetInt("width", 0),
					"height": req.GetInt("height", 0), "fit": req.GetString("fit", ""),
				})
			})
		},
	)

	// overlay
	s.AddTool(
		mcp.NewTool("overlay", mcp.WithDescription("水印/画中画：overlay 图叠到 background 视频 (x,y)。返回 task_id"),
			mcp.WithString("background", mcp.Required()), mcp.WithString("overlay", mcp.Required()),
			mcp.WithNumber("x"), mcp.WithNumber("y"), mcp.WithString("scale")),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("overlay", map[string]interface{}{
					"background": req.GetString("background", ""), "overlay": req.GetString("overlay", ""),
					"x": req.GetInt("x", 10), "y": req.GetInt("y", 10), "scale": req.GetString("scale", ""),
				})
			})
		},
	)

	// subtitle
	s.AddTool(
		mcp.NewTool("subtitle", mcp.WithDescription("烧录字幕（srt/ass）到视频。返回 task_id"),
			mcp.WithString("input", mcp.Required()), mcp.WithString("subtitle", mcp.Required()),
			mcp.WithString("style")),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("subtitle", map[string]interface{}{
					"input": req.GetString("input", ""), "subtitle": req.GetString("subtitle", ""),
					"style": req.GetString("style", ""),
				})
			})
		},
	)

	// audio
	s.AddTool(
		mcp.NewTool("audio", mcp.WithDescription("音频处理：extract/mix/volume/silence_remove/normalize。返回 task_id"),
			mcp.WithString("input", mcp.Required()),
			mcp.WithString("operation", mcp.Required(), mcp.Description("extract|mix|volume|silence_remove|normalize")),
			mcp.WithString("bg_music"), mcp.WithNumber("volume_db"), mcp.WithNumber("target_lufs")),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("audio", map[string]interface{}{
					"input": req.GetString("input", ""), "operation": req.GetString("operation", ""),
					"bg_music": req.GetString("bg_music", ""), "volume_db": req.GetFloat("volume_db", 0),
					"target_lufs": req.GetFloat("target_lufs", 0),
				})
			})
		},
	)

	// gif
	s.AddTool(
		mcp.NewTool("gif", mcp.WithDescription("视频片段生成 GIF。返回 task_id"),
			mcp.WithString("input", mcp.Required()),
			mcp.WithString("start"), mcp.WithString("duration"),
			mcp.WithNumber("fps"), mcp.WithNumber("width")),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("gif", map[string]interface{}{
					"input": req.GetString("input", ""), "start": req.GetString("start", ""),
					"duration": req.GetString("duration", ""), "fps": req.GetInt("fps", 10),
					"width": req.GetInt("width", 480),
				})
			})
		},
	)

	// task_status（长任务轮询）
	s.AddTool(
		mcp.NewTool("task_status", mcp.WithDescription("查询任务状态与进度。长任务需轮询至 done/failed"),
			mcp.WithString("task_id", mcp.Required())),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			id, _ := req.RequireString("task_id")
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Get("tasks/"+id, nil)
			})
		},
	)

	// quality_check（同步）
	s.AddTool(
		mcp.NewTool("quality_check", mcp.WithDescription("质量门：检测黑帧/静音区间，交付前调用"),
			mcp.WithString("input", mcp.Required())),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			input, _ := req.RequireString("input")
			return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
				return c.Post("quality-check", map[string]string{"input": input})
			})
		},
	)

	// ===== 全量模式的 3 个低频工具 =====
	if full {
		s.AddTool(
			mcp.NewTool("filter", mcp.WithDescription("高级：自定义 ffmpeg filter_complex（白名单滤镜）。返回 task_id"),
				mcp.WithString("input", mcp.Required()), mcp.WithString("filter_complex", mcp.Required())),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				input, _ := req.RequireString("input")
				fc, _ := req.RequireString("filter_complex")
				return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
					return c.Post("filter", map[string]string{"input": input, "filter_complex": fc})
				})
			},
		)
		s.AddTool(
			mcp.NewTool("task_list", mcp.WithDescription("列出最近任务"), mcp.WithNumber("limit")),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				limit := req.GetInt("limit", 50)
				return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
					return c.Get("tasks", map[string]string{"limit": fmt.Sprint(limit)})
				})
			},
		)
		s.AddTool(
			mcp.NewTool("cancel_task", mcp.WithDescription("取消运行中的任务"),
				mcp.WithString("task_id", mcp.Required())),
			func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				id, _ := req.RequireString("task_id")
				return forward(ctx, b, func(c *backend.Client) ([]byte, error) {
					return c.Delete("tasks/" + id)
				})
			},
		)
	}
}

func registerResources(s *server.MCPServer, b *backend.Client) {
	// 静态资源：任务列表
	s.AddResource(
		mcp.NewResource("video://tasks", "任务列表",
			mcp.WithResourceDescription("最近 FFmpeg 任务列表"), mcp.WithMIMEType("application/json")),
		func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			data, err := b.Get("tasks", map[string]string{"limit": "50"})
			if err != nil {
				return nil, err
			}
			return []mcp.ResourceContents{mcp.TextResourceContents{
				URI: "video://tasks", MIMEType: "application/json", Text: string(data),
			}}, nil
		},
	)
	// 资源模板：任务结果
	s.AddResourceTemplate(
		mcp.NewResourceTemplate("video://task/{task_id}/result", "任务结果",
			mcp.WithTemplateDescription("任务输出元数据")),
		func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			id := req.Params.URI
			taskID := id[len("video://task/"):]
			taskID = taskID[:len(taskID)-len("/result")]
			data, err := b.Get("tasks/"+taskID, nil)
			text := string(data)
			if err != nil {
				text = fmt.Sprintf(`{"ok":false,"error":"%s"}`, err.Error())
			}
			return []mcp.ResourceContents{mcp.TextResourceContents{
				URI: req.Params.URI, MIMEType: "application/json", Text: text,
			}}, nil
		},
	)
}

func registerPrompts(s *server.MCPServer) {
	s.AddPrompt(
		mcp.NewPrompt("edit_workflow",
			mcp.WithPromptDescription("标准视频编辑工作流：探测→编辑→质量检查→交付"),
			mcp.WithArgument("goal", mcp.ArgumentDescription("编辑目标")),
			mcp.WithArgument("input_path", mcp.RequiredArgument(), mcp.ArgumentDescription("输入文件"))),
		func(ctx context.Context, req mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			goal := req.Params.Arguments["goal"]
			input := req.Params.Arguments["input_path"]
			text := fmt.Sprintf("目标：%s\n输入：%s\n\n流程：1) probe 探测 2) 选择编辑工具提交任务 3) task_status 轮询至 done 4) quality_check 质量门 5) 从 output_path 汇报成片。",
				goal, input)
			return mcp.NewGetPromptResult("视频编辑工作流",
				[]mcp.PromptMessage{mcp.NewPromptMessage(mcp.RoleAssistant, mcp.NewTextContent(text))}), nil
		},
	)
	s.AddPrompt(
		mcp.NewPrompt("short_video_recipe",
			mcp.WithPromptDescription("短视频配方：裁剪→竖屏→字幕→质量门"),
			mcp.WithArgument("input_path", mcp.RequiredArgument())),
		func(ctx context.Context, req mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			input := req.Params.Arguments["input_path"]
			text := fmt.Sprintf("把 %s 制作成竖屏短视频：1) probe 2) cut 裁剪高光 3) 轮询 4) scale 1080x1920 cover 5) 轮询 6) subtitle 7) quality_check 8) 汇报。每步都轮询确认。", input)
			return mcp.NewGetPromptResult("短视频配方",
				[]mcp.PromptMessage{mcp.NewPromptMessage(mcp.RoleAssistant, mcp.NewTextContent(text))}), nil
		},
	)
}
