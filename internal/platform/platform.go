// Package platform —— 跨平台差异隔离层。
// 统一定义系统代理 / CA 信任 / 网卡枚举接口，实现按 OS 文件后缀隔离
// （system_proxy_windows.go / _linux.go / _darwin.go 等）。
// 业务层只依赖接口，禁止出现 runtime.GOOS 分支散写。
package platform

import (
	"strings"

	"netpocket/internal/capturetypes"
)

// ProxyAddr 拼接代理监听地址字符串（host:port）。
func ProxyAddr(host string, port int) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return "[" + host + "]:" + itoa(port)
	}
	return host + ":" + itoa(port)
}

// SystemProxySetter 系统代理设置接口（set/unset/get）。
type SystemProxySetter interface {
	Set(addr string) error // 接管操作系统 HTTP/HTTPS 代理
	Unset() error          // 还原
	Get() (string, bool, error)
}

// CaTrustChecker CA 信任状态检测与安装接口。
type CaTrustChecker interface {
	IsTrusted(fingerprint string) (bool, error) // 查询系统证书库
	InstallCertPath(path string) error          // 引导安装（可选提权）
}

// NicEnumerator 网卡枚举与权限检测接口。
type NicEnumerator interface {
	ListInterfaces() ([]capturetypes.NetworkInterface, error)
	DriverAvailable() (bool, string) // (是否可用, 版本/缺失说明)
	HasCapturePermission() (bool, string)
}

// CaInfo CA 证书信息（GetCaInfo 绑定返回，JSON 驼峰与前端 ProxyConfig 中 CA 字段对应）。
type CaInfo struct {
	Generated    bool   `json:"generated"`
	Trusted      bool   `json:"trusted"`
	Fingerprint  string `json:"fingerprint"` // SHA-256
	GeneratedAt  string `json:"generatedAt"`
	CertFilePath string `json:"certFilePath"` // 绿色目录 ca/ca.crt
}

// CollectEnvChecks 聚合环境自检项（对应 PRD §4.9 五项自检）。
// 由各 OS 实现文件提供具体探测，此处只做组装。
func CollectEnvChecks(rootDir string) ([]capturetypes.EnvCheckItem, error) {
	items := make([]capturetypes.EnvCheckItem, 0, 5)
	items = append(items, webview2Check())
	items = append(items, npcapCheck())
	items = append(items, caTrustCheck(rootDir))
	items = append(items, uacCheck())
	items = append(items, storageWritableCheck(rootDir))
	return items, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
