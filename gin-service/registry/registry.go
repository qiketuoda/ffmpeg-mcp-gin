// Package registry 组合根：所有依赖在此单点创建，bottom-up 顺序注入。
// 严格遵循 gin-dependency-injection-pattern：全局变量延迟初始化 + Init() + GetXxxController()。
package registry

import (
	"fmt"

	"ffmpeg-mcp/gin-service/config"
	"ffmpeg-mcp/gin-service/controller"
	"ffmpeg-mcp/gin-service/pkg/executor"
	"ffmpeg-mcp/gin-service/pkg/ffmpeg"
	"ffmpeg-mcp/gin-service/pkg/storage"
	"ffmpeg-mcp/gin-service/pkg/store"
	"ffmpeg-mcp/gin-service/service"
)

// ===== 1. 全局变量（延迟初始化） =====
var (
	taskStore        store.TaskStore
	coordinator      store.Coordinator
	engine           *ffmpeg.Engine
	objStore         storage.ObjectStore
	ffmpegService    service.FFmpegService
	ffmpegController *controller.FFmpegController
)

// ===== 2. 统一初始化（bottom-up） =====
func Init(cfg *config.Config) error {
	var err error

	// DAO 层：统一 TaskStore 接口 + 工厂（sqlite | pg，可叠加 Redis 缓存层）
	taskStore, err = store.NewTaskStore(store.TaskStoreConfig{
		Backend:        cfg.DBBackend,
		DBPath:         cfg.DBPath,
		PGDSN:          cfg.PGDSN,
		PGMaxConns:     int32(cfg.PGMaxConns),
		WithRedis:      cfg.WithRedis,
		RedisAddr:      cfg.RedisAddr,
		RedisPassword:  cfg.RedisPassword,
		RedisDB:        cfg.RedisDB,
		CacheTTLSec:    cfg.CacheTTLSec,
		ProgressTTLSec: cfg.ProgressTTLSec,
		KeyPrefix:      "ffmpeg",
	})
	if err != nil {
		return fmt.Errorf("init store: %w", err)
	}

	// Redis 协同层：进度/锁/跨实例取消。未开启时用 Noop（进程内语义）。
	coordinator = store.NoopCoordinator{}
	if cfg.WithRedis {
		coordinator, err = store.NewRedisCoordinator(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, "ffmpeg", cfg.CacheTTLSec)
		if err != nil {
			return fmt.Errorf("init redis coordinator: %w", err)
		}
	}

	// 引擎层：ffmpeg/ffprobe 进程封装
	engine, err = ffmpeg.NewEngine(
		cfg.FFmpegBin, cfg.FFprobeBin,
		cfg.WorkDir, cfg.OutputDir, cfg.AllowedDirs,
		cfg.MaxFileSizeMB, cfg.MaxConcurrency, cfg.TaskTimeoutSec,
	)
	if err != nil {
		return fmt.Errorf("init ffmpeg engine: %w", err)
	}

	// 存储层：单环境变量切换 local/cos/oss（产物落盘 + 预签名下载链接）
	objStore, err = storage.NewStore(storage.Config{
		Backend:       cfg.StorageBackend,
		PublicBaseURL: cfg.PublicBaseURL,
		KeyPrefix:     cfg.StorageKeyPrefix,
		SignTTL:       cfg.StorageSignTTL,
		COSBucket:     cfg.COSBucket, COSRegion: cfg.COSRegion,
		COSSecretID: cfg.COSSecretID, COSSecretKey: cfg.COSSecretKey, COSMountDir: cfg.COSMountDir,
		OSSBucket: cfg.OSSBucket, OSSEndpoint: cfg.OSSEndpoint,
		OSSAccessKeyID: cfg.OSSAccessKeyID, OSSAccessKeySecret: cfg.OSSAccessKeySecret,
	})
	if err != nil {
		return fmt.Errorf("init storage: %w", err)
	}

	// Service 层：构造函数注入 DAO + Engine + Storage + Coordinator
	ffmpegService = service.NewFFmpegService(taskStore, engine, objStore, cfg.StorageSignTTL, coordinator)
	// 任务执行器：local（进程内）| queue（外部 Worker，SCF 异步调用/消息队列）
	ffmpegService.SetExecutor(executor.NewExecutor(cfg.ExecutorMode, cfg.QueueEndpoint, cfg.QueueToken))

	// Controller 层：构造函数注入 Service
	ffmpegController = controller.NewFFmpegController(ffmpegService, cfg.MaxFileSizeMB)

	return nil
}

// ===== 3. 依赖获取函数 =====
func GetFFmpegController() *controller.FFmpegController { return ffmpegController }
func GetFFmpegService() service.FFmpegService           { return ffmpegService }
func GetTaskStore() store.TaskStore                     { return taskStore }
func GetCoordinator() store.Coordinator                 { return coordinator }
func GetEngine() *ffmpeg.Engine                         { return engine }
func GetObjectStore() storage.ObjectStore               { return objStore }

// Close 释放资源，供优雅退出调用。
func Close() error {
	if coordinator != nil {
		_ = coordinator.Close()
	}
	if taskStore != nil {
		return taskStore.Close()
	}
	return nil
}
