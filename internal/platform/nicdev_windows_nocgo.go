//go:build windows && !cgo

// nicdev_windows_nocgo.go —— CGO 未启用时的网卡枚举降级实现。
// 保持无 MinGW-w64/Npcap SDK 环境下构建绿色：返回结构化错误码引导用户以 CGO 构建。
package platform

import (
	"netpocket/internal/apperr"
	"netpocket/internal/capturetypes"
)

func listPcapInterfaces() ([]capturetypes.NetworkInterface, error) {
	return nil, apperr.New(apperr.CodeDriverMissing,
		"当前构建未启用 CGO，无法枚举网卡。请安装 MinGW-w64 与 Npcap SDK 后以 CGO_ENABLED=1 重新构建。")
}
