//go:build windows

// npcap_install_windows.go —— 内嵌 Npcap 安装包的一键安装。
// 安装包经 go:embed 打进可执行文件：检测到未安装时，解包到临时目录并以管理员权限静默安装，
// 免去用户自行访问 npcap.com 下载的步骤。
package platform

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"golang.org/x/sys/windows"

	"netpocket/internal/apperr"
	"netpocket/internal/capturetypes"
)

// npcapAssets 内嵌 assets/ 目录（安装包 + README）。
//
//go:embed assets/*
var npcapAssets embed.FS

const (
	npcapInstallerGlob = "assets/npcap-*.exe"
	// npcapSilentArgs Npcap 安装器（NSIS）静默参数：
	//   /S                     静默安装
	//   /winpcap_mode=yes      提供 WinPcap API 兼容（gopacket/pcap 依赖 wpcap.dll）
	//   /loopback_support=yes  安装回环适配器，便于抓取 127.0.0.1 代理流量
	npcapSilentArgs = "/S /winpcap_mode=yes /loopback_support=yes"
	npcapTempPrefix = "netpocket-npcap-"
	npcapTempMaxAge = 24 * time.Hour
)

// NpcapInstalled 返回本机已安装的 Npcap 版本。
func NpcapInstalled() (string, bool) { return npcapVersion() }

// bundledNpcapInstaller 返回内嵌安装包在 embed.FS 中的路径；未打包时返回空串。
func bundledNpcapInstaller() (string, error) {
	matches, err := fs.Glob(npcapAssets, npcapInstallerGlob)
	if err != nil {
		return "", err
	}
	if len(matches) == 0 {
		return "", nil
	}
	// 多版本共存时取文件名排序最后的（版本号最大的惯例命名）。
	sort.Strings(matches)
	return matches[len(matches)-1], nil
}

// InstallNpcap 使用内嵌安装包安装 Npcap。
// 已安装时直接返回 already；否则解包并以管理员权限启动静默安装，返回 launched。
// 安装程序异步执行，调用方应轮询 NpcapInstalled 或重新执行环境自检确认结果。
func InstallNpcap() (capturetypes.NpcapInstallResult, error) {
	if ver, ok := npcapVersion(); ok {
		return capturetypes.NpcapInstallResult{
			Status:  "already",
			Version: ver,
			Message: "Npcap v" + ver + " 已安装，无需重复安装",
		}, nil
	}

	asset, err := bundledNpcapInstaller()
	if err != nil {
		return capturetypes.NpcapInstallResult{}, apperr.New(apperr.CodeInternal, "读取内嵌安装包失败："+err.Error())
	}
	if asset == "" {
		return capturetypes.NpcapInstallResult{}, apperr.New(apperr.CodeDriverMissing,
			"当前程序未内置 Npcap 安装包，请从 npcap.com 手动下载安装")
	}

	data, err := npcapAssets.ReadFile(asset)
	if err != nil {
		return capturetypes.NpcapInstallResult{}, apperr.New(apperr.CodeInternal, "读取内嵌安装包失败："+err.Error())
	}

	dir, err := os.MkdirTemp("", npcapTempPrefix)
	if err != nil {
		return capturetypes.NpcapInstallResult{}, apperr.New(apperr.CodeInternal, "创建临时目录失败："+err.Error())
	}
	cleanupOldNpcapTemp(dir)

	exePath := filepath.Join(dir, filepath.Base(asset))
	if err := os.WriteFile(exePath, data, 0o755); err != nil {
		return capturetypes.NpcapInstallResult{}, apperr.New(apperr.CodeInternal, "写入安装包失败："+err.Error())
	}

	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exePath)
	args, _ := windows.UTF16PtrFromString(npcapSilentArgs)
	cwd, _ := windows.UTF16PtrFromString(dir)

	if err := windows.ShellExecute(0, verb, file, args, cwd, windows.SW_SHOWNORMAL); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return capturetypes.NpcapInstallResult{}, apperr.New(apperr.CodePermissionDenied,
				"已取消管理员授权（UAC），Npcap 未安装")
		}
		return capturetypes.NpcapInstallResult{}, apperr.New(apperr.CodePermissionDenied,
			"启动 Npcap 安装程序失败："+err.Error())
	}

	return capturetypes.NpcapInstallResult{
		Status:  "launched",
		Message: "Npcap 安装程序已启动，请在 UAC 弹窗中允许管理员权限；安装完成后点击「重新检测」。",
	}, nil
}

// cleanupOldNpcapTemp 清理历史解包目录，避免临时目录无限累积。
// 仅删除超过 24 小时且非本次创建的目录；删除失败忽略（可能仍被安装器占用）。
func cleanupOldNpcapTemp(current string) {
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-npcapTempMaxAge)
	for _, e := range entries {
		if !e.IsDir() || len(e.Name()) < len(npcapTempPrefix) || e.Name()[:len(npcapTempPrefix)] != npcapTempPrefix {
			continue
		}
		p := filepath.Join(os.TempDir(), e.Name())
		if p == current {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.RemoveAll(p)
	}
}
