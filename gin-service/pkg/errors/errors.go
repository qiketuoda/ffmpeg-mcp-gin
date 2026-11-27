package errors

import "fmt"

// BusinessError 业务校验失败 → HTTP 400。
type BusinessError struct {
	Message string
}

func (e *BusinessError) Error() string { return e.Message }

func Business(format string, args ...interface{}) error {
	return &BusinessError{Message: fmt.Sprintf(format, args...)}
}

// NotFoundError 资源不存在 → HTTP 404。
type NotFoundError struct {
	Message string
}

func (e *NotFoundError) Error() string { return e.Message }

func NotFound(format string, args ...interface{}) error {
	return &NotFoundError{Message: fmt.Sprintf(format, args...)}
}

// UnauthorizedError 鉴权失败 → HTTP 401。
type UnauthorizedError struct {
	Message string
}

func (e *UnauthorizedError) Error() string { return e.Message }

func Unauthorized(format string, args ...interface{}) error {
	return &UnauthorizedError{Message: fmt.Sprintf(format, args...)}
}
