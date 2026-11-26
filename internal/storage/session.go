// Package storage —— 会话式本地落盘（无数据库）。
// 目录结构：sessions/<session>/ { meta.json, http_index.jsonl, http_bodies/, nic_packets.jsonl, capture.pcapng }
package storage

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"netpocket/internal/capturetypes"
)

// ErrSessionNotFound / ErrRecordNotFound 供绑定层映射结构化错误码。
var (
	ErrSessionNotFound = errors.New("storage: session directory not found")
	ErrRecordNotFound  = errors.New("storage: record not found")
)

// StorageInfo 存储根目录与降级标记（GetStorageInfo 绑定返回）。
type StorageInfo struct {
	RootDir  string `json:"rootDir"`
	Degraded bool   `json:"degraded"`
}

// ResolveRootDir 探测 exe 同级目录可写性；不可写时降级到 os.UserConfigDir()/NetPocket/。
// 返回 (根目录, 是否降级, 错误)。降级标记会写入 meta.json 并由前端 toast 提示。
func ResolveRootDir() (string, bool, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", false, err
	}
	portableRoot := filepath.Join(filepath.Dir(exePath), "sessions")
	if dirWritable(filepath.Dir(exePath)) {
		return portableRoot, false, nil
	}

	userDir, err := os.UserConfigDir()
	if err != nil {
		return "", false, err
	}
	fallback := filepath.Join(userDir, "NetPocket", "sessions")
	if err := os.MkdirAll(fallback, 0o755); err != nil {
		return "", false, err
	}
	return fallback, true, nil
}

func dirWritable(dir string) bool {
	probe := filepath.Join(dir, ".netpocket-write-probe")
	f, err := os.Create(probe)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return true
}

// ListSessions 扫描根目录下全部会话目录，读取 meta.json（只读轻量元信息）。
func ListSessions(root string) ([]capturetypes.SessionFolder, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	sessions := make([]capturetypes.SessionFolder, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sess, err := readMeta(filepath.Join(root, e.Name()))
		if err != nil {
			continue // 损坏目录跳过，不阻塞整体列表
		}
		sessions = append(sessions, *sess)
	}
	return sessions, nil
}

// CreateSession 新建会话目录（命名 session-<yyyyMMdd-HHmmss>）并写入初始 meta.json。
func CreateSession(root, title string) (*capturetypes.SessionFolder, error) {
	now := time.Now()
	folderName := "session-" + now.Format("20060102-150405")
	dir := filepath.Join(root, folderName)
	if err := os.MkdirAll(filepath.Join(dir, "http_bodies"), 0o755); err != nil {
		return nil, err
	}

	sess := &capturetypes.SessionFolder{
		ID:         folderName,
		FolderName: folderName,
		Title:      defaultTitle(title, now),
		CreatedAt:  now.Format("2006-01-02 15:04:05"),
		UpdatedAt:  now.Format("2006-01-02 15:04:05"),
		Status:     "active",
		Notes:      "新建独立会话目录，自动写入 meta.json 与 http_index.jsonl。",
	}
	if err := writeMeta(dir, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// DeleteSessions 批量删除会话目录，返回实际删除数。
func DeleteSessions(root string, ids []string) (int, error) {
	deleted := 0
	for _, id := range ids {
		if !safeFolderName(id) {
			continue // 防路径穿越
		}
		if err := os.RemoveAll(filepath.Join(root, id)); err == nil {
			deleted++
		}
	}
	return deleted, nil
}

// CleanupExpiredSessions 删除创建于 7 天前的已归档会话（当前活跃会话豁免），返回删除数。
func CleanupExpiredSessions(root string) (int, error) {
	sessions, err := ListSessions(root)
	if err != nil {
		return 0, err
	}
	var ids []string
	for _, sess := range sessions {
		if sess.DaysAgo >= 7 && sess.Status != "active" {
			ids = append(ids, sess.ID)
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	return DeleteSessions(root, ids)
}

// ---- 配置持久化（业务配置走 Go 侧 config.json；UI 偏好由前端 localStorage 负责） ----

// LoadProxyConfig / SaveProxyConfig / LoadNicConfig / SaveNicConfig 读写根目录 config.json。
func LoadProxyConfig(root string) (capturetypes.ProxyConfig, error) {
	return loadConfig(root).Proxy, nil
}
func SaveProxyConfig(root string, cfg capturetypes.ProxyConfig) error {
	fileCfg := loadConfig(root)
	fileCfg.Proxy = cfg
	return saveConfig(root, fileCfg)
}
func LoadNicConfig(root string) (capturetypes.NicConfig, error) { return loadConfig(root).Nic, nil }
func SaveNicConfig(root string, cfg capturetypes.NicConfig) error {
	fileCfg := loadConfig(root)
	fileCfg.Nic = cfg
	return saveConfig(root, fileCfg)
}

// ---- 内部工具 ----

func sessionDir(root, sessionID string) string { return filepath.Join(root, sessionID) }

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// safeFolderName 仅允许会话目录命名字符，杜绝路径穿越。
func safeFolderName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

func defaultTitle(title string, now time.Time) string {
	if title != "" {
		return title
	}
	return "新录制会话 (" + now.Format("15:04") + ")"
}
