//go:build windows

// Windows 平台：UAC 提权检测与网卡枚举（枚举经 gopacket/pcap，动态加载 Npcap 的 wpcap.dll）。
package platform

import (
	"netpocket/internal/capturetypes"

	"golang.org/x/sys/windows"
)

// isElevated 检测当前进程令牌是否具备管理员权限（UAC 提升后的 elevated token）。
func isElevated() (bool, error) {
	return windows.GetCurrentProcessToken().IsElevated(), nil
}

// Nic 返回当前平台的网卡枚举实现。
func Nic() NicEnumerator { return windowsNic{} }

type windowsNic struct{}

func (windowsNic) ListInterfaces() ([]capturetypes.NetworkInterface, error) {
	return listPcapInterfaces()
}

func (windowsNic) DriverAvailable() (bool, string) {
	ver, ok := npcapVersion()
	if !ok {
		return false, "未检测到 Npcap，请安装并勾选 WinPcap 兼容模式"
	}
	return true, "Npcap v" + ver
}

func (windowsNic) HasCapturePermission() (bool, string) {
	elevated, _ := isElevated()
	if !elevated {
		return false, "标准用户权限，混杂模式全量抓包建议以管理员运行"
	}
	return true, "管理员权限"
}
