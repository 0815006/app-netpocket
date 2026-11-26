// Package apperr 定义统一结构化错误码与错误对象。
// 前端按 code 映射引导文案（见 .roo/rules/rules.md 第 6 节错误闭环）。
package apperr

import (
	"errors"
	"fmt"
)

// 错误码常量：区分可引导的用户动作。
const (
	CodePortOccupied     = "PORT_OCCUPIED"     // 端口被占用
	CodeInvalidPort      = "INVALID_PORT"      // 端口不合法
	CodeDriverMissing    = "DRIVER_MISSING"    // Npcap 等抓包驱动缺失
	CodePermissionDenied = "PERMISSION_DENIED" // 权限不足（UAC / 网卡混杂模式）
	CodeDirNotWritable   = "DIR_NOT_WRITABLE"  // 目录不可写
	CodeSessionNotFound  = "SESSION_NOT_FOUND" // 会话目录不存在
	CodeRecordNotFound   = "RECORD_NOT_FOUND"  // 记录不存在
	CodeCaNotTrusted     = "CA_NOT_TRUSTED"    // CA 未安装信任
	CodeInternal         = "INTERNAL"          // 内部错误
)

// ErrObj 结构化错误对象（JSON 驼峰，与前端 Result<T> 包装对齐）。
type ErrObj struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error 实现标准 error 接口。
func (e *ErrObj) Error() string { return fmt.Sprintf("[%s] %s", e.Code, e.Message) }

// New 构造带错误码的结构化错误。
func New(code, message string) error { return &ErrObj{Code: code, Message: message} }

// From 将任意 error 转换为 *ErrObj；已是结构化错误则透传，否则归为 INTERNAL。
func From(err error) *ErrObj {
	if err == nil {
		return nil
	}
	var obj *ErrObj
	if errors.As(err, &obj) {
		return obj
	}
	return &ErrObj{Code: CodeInternal, Message: err.Error()}
}
