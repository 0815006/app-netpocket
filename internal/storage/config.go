// config.go —— 业务配置文件读写（根目录 config.json，无数据库）。
package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"netpocket/internal/capturetypes"
)

// fileConfig config.json 磁盘结构（业务配置统一落盘处）。
type fileConfig struct {
	Proxy capturetypes.ProxyConfig `json:"proxy"`
	Nic   capturetypes.NicConfig   `json:"nic"`
}

var configMu sync.Mutex

func configPath(root string) string { return filepath.Join(root, "config.json") }

func loadConfig(root string) fileConfig {
	configMu.Lock()
	defer configMu.Unlock()

	cfg := fileConfig{
		Proxy: capturetypes.ProxyConfig{
			ListenHost:          "127.0.0.1",
			ListenPort:          8888,
			HTTPSDecryptEnabled: true,
		},
		Nic: capturetypes.NicConfig{
			MaxPackets:      5000,
			SnaplenBytes:    2048,
			PromiscuousMode: true,
		},
	}
	data, err := os.ReadFile(configPath(root))
	if err != nil {
		return cfg // 首次启动使用默认值
	}
	_ = json.Unmarshal(data, &cfg) // 损坏配置回退默认值，不阻塞启动
	return cfg
}

func saveConfig(root string, cfg fileConfig) error {
	configMu.Lock()
	defer configMu.Unlock()

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	// 首次启动时会话根目录尚未创建（CreateSession 才建目录），
	// 直接写 config.json 会因父目录不存在而失败，故先确保根目录存在。
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	return os.WriteFile(configPath(root), data, 0o644)
}
