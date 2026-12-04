//go:build windows

// capture_windows.go —— 真实网卡抓包（gopacket/pcap）。
// Windows 上 gopacket/pcap 通过 syscall 动态加载 Npcap 提供的 wpcap.dll，
// 无需 CGO / MinGW / Npcap SDK；运行期只依赖已安装的 Npcap 驱动。
package nicengine

import (
	"strings"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/pcap"

	"netpocket/internal/apperr"
)

// pcapHandle 适配 pcap.Handle 到 captureHandle 接口。
type pcapHandle struct{ h *pcap.Handle }

func (p *pcapHandle) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	data, ci, err := p.h.ReadPacketData()
	if err == pcap.NextErrorTimeoutExpired {
		return nil, ci, errCaptureTimeout // 归一化为共享层哨兵错误：读包超时继续等待
	}
	return data, ci, err
}

func (p *pcapHandle) SetBPFFilter(expr string) error { return p.h.SetBPFFilter(expr) }

func (p *pcapHandle) Close() { p.h.Close() }

// openCapture 打开指定网卡的实时捕获句柄。
// 失败时映射为结构化错误码：缺驱动 / 权限不足 / 设备不存在。
func openCapture(device string, snaplen int32, promisc bool) (captureHandle, error) {
	h, err := pcap.OpenLive(device, snaplen, promisc, 500*time.Millisecond)
	if err != nil {
		return nil, mapPcapError(err)
	}
	return &pcapHandle{h: h}, nil
}

// mapPcapError 把 pcap.OpenLive 错误映射为可引导的结构化错误码。
func mapPcapError(err error) error {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "no such device"),
		strings.Contains(msg, "not found"),
		strings.Contains(msg, "没有这样的设备"):
		return apperr.New(apperr.CodeInternal, "网卡不存在或已被移除，请重新选择网卡："+err.Error())
	case strings.Contains(msg, "permission denied"),
		strings.Contains(msg, "access denied"),
		strings.Contains(msg, "拒绝访问"),
		strings.Contains(msg, "0x5"):
		return apperr.New(apperr.CodePermissionDenied, "缺少抓包权限，请以管理员身份运行 NetPocket："+err.Error())
	case strings.Contains(msg, "wpcap"),
		strings.Contains(msg, "no suitable device"),
		strings.Contains(msg, "driver"),
		strings.Contains(msg, "npcap"),
		strings.Contains(msg, "找不到"),
		strings.Contains(msg, "未安装"):
		return apperr.New(apperr.CodeDriverMissing, "未检测到 Npcap 抓包驱动，请在环境检测页一键安装 Npcap："+err.Error())
	default:
		return apperr.New(apperr.CodeInternal, "打开网卡失败："+err.Error())
	}
}
