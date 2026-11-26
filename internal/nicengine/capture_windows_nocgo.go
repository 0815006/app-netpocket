//go:build windows && !cgo

// capture_windows_nocgo.go —— CGO 未启用时的捕获降级实现。
// 保持无 MinGW-w64/Npcap SDK 环境可构建绿色包：返回结构化错误码引导用户以 CGO 构建。
package nicengine

import (
	"netpocket/internal/apperr"
)

// openCapture 无 CGO 环境下无法调用 gopacket/pcap。
func openCapture(device string, snaplen int32, promisc bool) (captureHandle, error) {
	return nil, apperr.New(apperr.CodeDriverMissing,
		"当前构建未启用 CGO，无法进行网卡抓包。请安装 MinGW-w64 与 Npcap SDK 后以 CGO_ENABLED=1 重新构建。")
}
