//go:build windows

// Windows 平台实现：系统代理注册表、Npcap 检测、UAC 权限、WebView2 探测、目录可写性。
package platform

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"netpocket/internal/apperr"
	"netpocket/internal/capturetypes"
)

// ---- 系统代理（HKCU\...\Internet Settings） ----

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

type windowsSystemProxy struct{}

// SystemProxy 返回当前平台的系统代理实现。
func SystemProxy() SystemProxySetter { return windowsSystemProxy{} }

func (windowsSystemProxy) Set(addr string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return apperr.New(apperr.CodePermissionDenied, "无法写入系统代理配置（注册表权限不足）: "+err.Error())
	}
	defer k.Close()
	if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
		return err
	}
	return k.SetStringValue("ProxyServer", addr)
}

func (windowsSystemProxy) Unset() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return apperr.New(apperr.CodePermissionDenied, "无法还原系统代理配置: "+err.Error())
	}
	defer k.Close()
	return k.SetDWordValue("ProxyEnable", 0)
}

func (windowsSystemProxy) Get() (string, bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return "", false, err
	}
	defer k.Close()
	enabled, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil {
		return "", false, nil
	}
	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil {
		return "", enabled == 1, nil
	}
	return server, enabled == 1, nil
}

// ---- Npcap 驱动检测 ----

// npcapServiceName Npcap 内核驱动服务名（WinPcap 兼容模式为 npf）。
const npcapServiceName = "NPCAP"

func npcapVersion() (string, bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Npcap`, registry.QUERY_VALUE)
	if err != nil {
		// 32 位进程视图回退 WOW6432Node
		k, err = registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Npcap`, registry.QUERY_VALUE)
		if err != nil {
			return "", false
		}
	}
	defer k.Close()
	ver, _, err := k.GetStringValue("Version")
	if err != nil {
		return "", false
	}
	return ver, true
}

// ---- CA 证书（绿色目录 ca/ 下 ca.crt + ca.key，首次启动生成后复用） ----

// LoadCaInfo 读取 CA 信息并查询系统信任状态（不存在则自动生成一次）。
func LoadCaInfo(rootDir string) (CaInfo, error) {
	pair, err := EnsureCa(rootDir)
	if err != nil {
		return CaInfo{CertFilePath: filepath.Join(CaDirPath(rootDir), caCertFile)}, err
	}
	info := CaInfo{
		Generated:    true,
		Fingerprint:  shortFingerprint(pair.Fingerprint),
		GeneratedAt:  pair.GeneratedAt,
		CertFilePath: pair.CertPath,
	}
	info.Trusted = certTrustedInRootStores(pair.Fingerprint)
	return info, nil
}

// RegenerateCa 重新签发本地 CA（显式用户操作；重置信任状态需重新安装）。
// 返回的 Trusted 为新证书的信任状态：重签后几乎必为 false，须重新安装到系统信任库。
func RegenerateCa(rootDir string) (CaInfo, error) {
	pair, err := regenerateCa(rootDir)
	if err != nil {
		return CaInfo{}, err
	}
	return CaInfo{
		Generated:    true,
		Trusted:      certTrustedInRootStores(pair.Fingerprint),
		Fingerprint:  shortFingerprint(pair.Fingerprint),
		GeneratedAt:  pair.GeneratedAt,
		CertFilePath: pair.CertPath,
	}, nil
}

// ---- 环境自检项组装（Windows 实现） ----

func webview2Check() capturetypes.EnvCheckItem {
	const webview2Key = `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	version := ""
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, webview2Key, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetStringValue("pv"); err == nil {
			version = v
		}
		k.Close()
	}
	status, detail := "error", "未检测到 WebView2 Runtime"
	if version != "" {
		status, detail = "ok", "v"+version+" (x64)"
	}
	return capturetypes.EnvCheckItem{
		ID:              "env-webview2",
		Name:            "Microsoft Edge WebView2 Runtime",
		Category:        "runtime",
		Status:          status,
		VersionOrDetail: detail,
		Description:     "Wails 桌面前端渲染容器依赖项。",
		Guidance:        "缺失时请安装 Evergreen WebView2 Runtime 后重新运行自检。",
		ActionLabel:     "重新检测",
	}
}

func npcapCheck() capturetypes.EnvCheckItem {
	ver, ok := npcapVersion()
	status, detail := "error", "未安装 Npcap 驱动"
	if ok {
		status, detail = "ok", "Npcap v"+ver+" (WinPcap API 兼容)"
	}
	return capturetypes.EnvCheckItem{
		ID:              "env-npcap",
		Name:            "Npcap 底层网卡抓包驱动",
		Category:        "driver",
		Status:          status,
		VersionOrDetail: detail,
		Description:     "支持以太网帧、Loopback 回环流量与 BPF 内核级过滤。",
		Guidance:        "若缺失，可点击「一键安装 Npcap」使用程序内置安装包（需管理员授权）；缺失不影响 HTTP 代理抓包。",
		ActionLabel:     "校验驱动",
	}
}

func caTrustCheck(rootDir string) capturetypes.EnvCheckItem {
	info, _ := LoadCaInfo(rootDir)
	status, detail := "error", "尚未生成本地 CA 根证书"
	if info.Generated {
		if info.Trusted {
			status, detail = "ok", "已受信任 · CurrentUser\\Root"
		} else {
			status, detail = "warn", "已生成但未安装系统信任"
		}
	}
	return capturetypes.EnvCheckItem{
		ID:              "env-ca",
		Name:            "NetPocket 本地 CA 根证书信任状态",
		Category:        "certificate",
		Status:          status,
		VersionOrDetail: detail,
		Description:     "HTTPS 明文解密所需的本地签发根证书须写入受信任根证书颁发机构。",
		Guidance:        "在「抓包引擎与证书」页导出 .crt 并安装到「当前用户 → 受信任的根证书颁发机构」。",
		ActionLabel:     "验证证书链",
	}
}

func uacCheck() capturetypes.EnvCheckItem {
	elevated, _ := isElevated()
	status, detail := "warn", "当前为标准用户权限"
	if elevated {
		status, detail = "ok", "已获取管理员权限 (Elevated UAC)"
	}
	return capturetypes.EnvCheckItem{
		ID:              "env-uac",
		Name:            "管理员权限 (UAC / 网卡混杂模式)",
		Category:        "permission",
		Status:          status,
		VersionOrDetail: detail,
		Description:     "HTTP/HTTPS 代理无需提权；开启网卡混杂模式全量抓包建议以管理员运行。",
		Guidance:        "需要底层全量抓包时，右键以管理员身份运行 NetPocket.exe。",
		ActionLabel:     "重新检测",
	}
}

func storageWritableCheck(rootDir string) capturetypes.EnvCheckItem {
	writable := probeWritable(filepath.Dir(rootDir))
	status, detail := "warn", "程序目录只读，已降级至 "+rootDir
	if writable {
		status, detail = "ok", rootDir+" (可写)"
	}
	return capturetypes.EnvCheckItem{
		ID:              "env-storage",
		Name:            "便携目录读写权限",
		Category:        "permission",
		Status:          status,
		VersionOrDetail: detail,
		Description:     "绿色版优先在可执行文件同级目录保存配置、证书和会话文件夹。",
		Guidance:        "运行于 Program Files 或只读介质时将自动降级到用户 AppData 目录。",
		ActionLabel:     "检测可写性",
	}
}

func probeWritable(dir string) bool {
	probe := filepath.Join(dir, ".netpocket-write-probe")
	f, err := os.Create(probe)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return true
}

// shortFingerprint 展示用短指纹（完整 SHA-256 指纹的前 8 段）；完整指纹仅用于证书库比对。
func shortFingerprint(fullFp string) string {
	parts := strings.Split(fullFp, ":")
	if len(parts) > 8 {
		parts = parts[:8]
	}
	return strings.Join(parts, ":")
}
