package controller

import (
	"net/http"

	apperr "ffmpeg-mcp/gin-service/pkg/errors"

	"github.com/gin-gonic/gin"
)

// BaseController 控制器基类，统一响应与参数绑定（结构体嵌入复用）。
type BaseController struct{}

func NewBaseController() *BaseController { return &BaseController{} }

func (bc *BaseController) Response(c *gin.Context, data interface{}, err error) {
	if err != nil {
		bc.ErrorResponse(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "success", "data": data})
}

func (bc *BaseController) ErrorResponse(c *gin.Context, err error) {
	code := http.StatusInternalServerError
	message := err.Error()
	switch e := err.(type) {
	case *apperr.BusinessError:
		code = http.StatusBadRequest
		message = e.Message
	case *apperr.NotFoundError:
		code = http.StatusNotFound
		message = e.Message
	case *apperr.UnauthorizedError:
		code = http.StatusUnauthorized
		message = e.Message
	}
	c.JSON(code, gin.H{"code": code, "message": message, "data": nil})
}

func (bc *BaseController) BindAndValidate(c *gin.Context, obj interface{}) error {
	if err := c.ShouldBindJSON(obj); err != nil {
		return apperr.Business("参数校验失败: %v", err)
	}
	return nil
}
