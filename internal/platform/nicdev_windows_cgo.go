//go:build windows && cgo

// nicdev_windows_cgo.go —— 真实网卡枚举（gopacket/pcap，需 MinGW-w64 + Npcap SDK + CGO_ENABLED=1）。
// 用户安装 MinGW-w64 与 Npcap SDK 后，以 CGO_ENABLED=1 构建即启用本实现。
package platform

import (
	"net"
	"strings"

	"github.com/google/gopacket/pcap"

	"netpocket/internal/apperr"
	"netpocket/internal/capturetypes"
)

// libpcap 接口标志位（pcap_if_t.flags，libpcap 标准位定义，Go 侧未导出常量）。
const (
	pcapIfUp       = 0x1 // PCAP_IF_UP
	pcapIfLoopback = 0x2 // PCAP_IF_LOOPBACK
	pcapIfWireless = 0x8 // PCAP_IF_WIRELESS
)

// listPcapInterfaces 枚举本机全部抓包网卡，映射为前端 NetworkInterface 契约。
// ID 直接使用 pcap 设备名（如 \Device\NPF_{GUID}），nicengine OpenLive 以同一名称打开。
func listPcapInterfaces() ([]capturetypes.NetworkInterface, error) {
	devs, err := pcap.FindAllDevs()
	if err != nil {
		return nil, apperr.New(apperr.CodeDriverMissing, "枚举网卡失败（Npcap 未安装或服务未运行）: "+err.Error())
	}
	out := make([]capturetypes.NetworkInterface, 0, len(devs))
	for _, d := range devs {
		ip := firstIP(d.Addresses)
		out = append(out, capturetypes.NetworkInterface{
			ID:          d.Name,
			Name:        friendlyName(d.Name, d.Description),
			Description: d.Description,
			IP:          ip,
			MAC:         lookupMACByIP(ip),
			Status:      interfaceStatus(d.Flags),
			Kind:        interfaceKind(d.Flags, d.Description),
		})
	}
	return out, nil
}

// firstIP 取接口首个 IPv4 地址；无 IPv4 时回退首个 IPv6；全无返回空串。
func firstIP(addrs []pcap.InterfaceAddress) string {
	fallback := ""
	for _, a := range addrs {
		if a.IP == nil {
			continue
		}
		if a.IP.To4() != nil {
			return a.IP.String()
		}
		if fallback == "" {
			fallback = a.IP.String()
		}
	}
	return fallback
}

// friendlyName 从 Npcap 描述中提取友好名（"Network adapter '以太网' on local host" → 以太网）。
func friendlyName(devName, desc string) string {
	if s := extractQuoted(desc); s != "" {
		return s
	}
	// \Device\NPF_{GUID} → 截取 GUID 段作为兜底展示名
	if i := strings.LastIndex(devName, `_{`); i >= 0 && strings.HasSuffix(devName, "}") {
		return devName[i+1:]
	}
	if desc != "" {
		return desc
	}
	return devName
}

func extractQuoted(s string) string {
	i := strings.IndexByte(s, '\'')
	if i < 0 {
		return ""
	}
	rest := s[i+1:]
	j := strings.IndexByte(rest, '\'')
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func interfaceStatus(flags uint32) string {
	if flags&pcapIfUp != 0 {
		return "Up"
	}
	return "Down"
}

func interfaceKind(flags uint32, desc string) string {
	switch {
	case flags&pcapIfLoopback != 0:
		return "Loopback"
	case flags&pcapIfWireless != 0:
		return "Wi-Fi"
	case isVirtualDesc(desc):
		return "Virtual"
	default:
		return "Ethernet"
	}
}

func isVirtualDesc(desc string) bool {
	d := strings.ToLower(desc)
	for _, kw := range []string{"virtual", "vmware", "virtualbox", "hyper-v", "tap", "tun", "vpn"} {
		if strings.Contains(d, kw) {
			return true
		}
	}
	return false
}

// lookupMACByIP 用 IPv4 地址反查 net 接口的硬件地址（pcap 枚举不提供 MAC，按地址对齐）。
func lookupMACByIP(ip string) string {
	if ip == "" {
		return ""
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, ifi := range ifaces {
		addrs, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if strings.EqualFold(ipnet.IP.String(), ip) {
				return ifi.HardwareAddr.String()
			}
		}
	}
	return ""
}
