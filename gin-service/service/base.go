package service

import "ffmpeg-mcp/gin-service/pkg/store"

// BaseService 服务层基类，通过结构体嵌入复用通用任务 CRUD。
// 与技能范式一致：DAO 操作收敛到基类，业务 Service 只写业务规则。
type BaseService struct {
	TaskStore store.TaskStore
}

func NewBaseTaskService(s store.TaskStore) *BaseService {
	return &BaseService{TaskStore: s}
}

func (bs *BaseService) Create(t *store.Task) error         { return bs.TaskStore.Create(t) }
func (bs *BaseService) Update(t *store.Task) error         { return bs.TaskStore.Update(t) }
func (bs *BaseService) Get(id string) (*store.Task, error) { return bs.TaskStore.Get(id) }
func (bs *BaseService) List(limit, offset int) ([]*store.Task, error) {
	return bs.TaskStore.List(limit, offset)
}
func (bs *BaseService) Delete(id string) error { return bs.TaskStore.Delete(id) }
