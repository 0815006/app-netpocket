// meta.go —— 会话 meta.json 读写（会话元信息唯一事实源）。
package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"netpocket/internal/capturetypes"
)

const metaFileName = "meta.json"

func readMeta(dir string) (*capturetypes.SessionFolder, error) {
	data, err := os.ReadFile(filepath.Join(dir, metaFileName))
	if err != nil {
		return nil, err
	}
	var sess capturetypes.SessionFolder
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, err
	}
	sess.DaysAgo = daysAgoFrom(sess.CreatedAt)
	return &sess, nil
}

func writeMeta(dir string, sess *capturetypes.SessionFolder) error {
	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, metaFileName), data, 0o644)
}

func daysAgoFrom(createdAt string) int {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", createdAt, time.Local)
	if err != nil {
		return 0
	}
	return int(time.Since(t).Hours() / 24)
}
