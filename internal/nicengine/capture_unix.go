//go:build !windows

// capture_unix.go —— 非 Windows 平台降级实现。
// 当前 NetPocket 以 Windows 目标交付（见 .roo/rules/rules.md 第 8 节），
// 非 Windows 仅保证可编译：返回结构化错误码引导使用 Windows 构建。
package nicengine

import (
	"netpocket/internal/apperr"
)

func openCapture(device string, snaplen int32, promisc bool) (captureHandle, error) {
	return nil, apperr.New(apperr.CodeDriverMissing,
		"当前平台不支持底层网卡抓包，请使用 Windows 版本（需 Npcap 驱动）。")
}
