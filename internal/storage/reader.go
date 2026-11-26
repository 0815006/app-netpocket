// reader.go —— 索引顺序读取 + 单条详情按需定位读取（禁止为查详情全量加载会话）。
package storage

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"netpocket/internal/capturetypes"
)

const maxBodyReadBytes = 8 << 20 // 详情正文最大 8MB，防误读超大文件撑爆内存

// LoadHttpIndex 顺序扫 http_index.jsonl，返回轻量索引（不含正文）。
func LoadHttpIndex(root, sessionID string) ([]capturetypes.HttpRecord, error) {
	dir := sessionDir(root, sessionID)
	if !exists(dir) {
		return nil, ErrSessionNotFound
	}
	return scanJsonl[capturetypes.HttpRecord](filepath.Join(dir, httpIndexFile))
}

// LoadNicIndex 顺序扫 nic_packets.jsonl，返回网卡包索引（rawBytes 超阈值时为空，详情再读）。
func LoadNicIndex(root, sessionID string) ([]capturetypes.NicPacket, error) {
	dir := sessionDir(root, sessionID)
	if !exists(dir) {
		return nil, ErrSessionNotFound
	}
	return scanJsonl[capturetypes.NicPacket](filepath.Join(dir, nicIndexFile))
}

// LoadHttpDetail 按 id 定位单条索引并按需读正文文件与 WS 帧文件。
func LoadHttpDetail(root, sessionID, recordID string) (*capturetypes.HttpRecord, error) {
	rec, err := jsonlByIDHttp(root, sessionID, recordID)
	if err != nil {
		return nil, err
	}
	// WS/WSS 升级帧随连接生命周期增量落 http_bodies/ws-<id>.jsonl，详情时读回合入。
	if frames, err := scanJsonl[capturetypes.WsFrame](filepath.Join(sessionDir(root, sessionID), bodiesDir, "ws-"+recordID+".jsonl")); err == nil && len(frames) > 0 {
		rec.WsFrames = frames
	}
	if rec.ReqBodyFile != "" {
		body, err := readBodyFile(root, sessionID, rec.ReqBodyFile)
		if err == nil {
			rec.RequestBody = body
		}
	}
	if rec.ResBodyFile != "" {
		body, err := readBodyFile(root, sessionID, rec.ResBodyFile)
		if err == nil {
			rec.ResponseBody = body
		}
	}
	return rec, nil
}

// LoadNicPacketDetail 按 id 定位单条索引；rawBytes 落独立文件时按需读回。
func LoadNicPacketDetail(root, sessionID, packetID string) (*capturetypes.NicPacket, error) {
	pkt, err := jsonlByIDNic(root, sessionID, packetID)
	if err != nil {
		return nil, err
	}
	if pkt.RawBytes == nil {
		raw, err := os.ReadFile(filepath.Join(sessionDir(root, sessionID), nicRawDir, packetID+".bin"))
		if err == nil {
			pkt.RawBytes = raw
		}
	}
	return pkt, nil
}

// ---- 会话文件预览（FR-8-4 文件浏览器数据源） ----

// PreviewResult 会话内文件预览：文本截断预览 + 结构化条目。
type PreviewResult struct {
	Name      string        `json:"name"`
	Path      string        `json:"path"`
	Size      int64         `json:"size"`
	Kind      string        `json:"kind"` // meta | httpIndex | nicIndex | pcapng | body | raw | unknown
	Text      string        `json:"text"` // 文本预览（截断）
	Truncated bool          `json:"truncated"`
	Items     []PreviewItem `json:"items,omitempty"`
}

// PreviewItem 预览条目（如前 N 行索引、载荷文件清单）。
type PreviewItem struct {
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Line   string `json:"line,omitempty"` // 索引行原文
}

// ListSessionFiles 枚举会话目录内文件（含子目录一层），返回预览列表。
func ListSessionFiles(root, sessionID string) ([]PreviewResult, error) {
	dir := sessionDir(root, sessionID)
	if !exists(dir) {
		return nil, ErrSessionNotFound
	}
	out := make([]PreviewResult, 0, 8)

	add := func(name, rel string, kind string) {
		p := filepath.Join(dir, rel)
		info, err := os.Stat(p)
		if err != nil {
			return
		}
		out = append(out, PreviewResult{Name: name, Path: rel, Size: info.Size(), Kind: kind})
	}

	add("meta.json", "meta.json", "meta")
	add("http_index.jsonl", httpIndexFile, "httpIndex")
	add("nic_packets.jsonl", nicIndexFile, "nicIndex")
	add("capture.pcapng", pcapngFile, "pcapng")
	// 载荷目录一层
	bodies := filepath.Join(dir, bodiesDir)
	if entries, err := os.ReadDir(bodies); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				add(e.Name(), bodiesDir+"/"+e.Name(), "body")
			}
		}
	}
	raws := filepath.Join(dir, nicRawDir)
	if entries, err := os.ReadDir(raws); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				add(e.Name(), nicRawDir+"/"+e.Name(), "raw")
			}
		}
	}
	return out, nil
}

// PreviewSessionFile 读取单文件预览：文本类返回截断文本 + 前 N 行条目。
func PreviewSessionFile(root, sessionID, relPath string) (*PreviewResult, error) {
	dir := sessionDir(root, sessionID)
	if !exists(dir) {
		return nil, ErrSessionNotFound
	}
	if !safeRelPath(relPath) {
		return nil, ErrRecordNotFound
	}
	full := filepath.Join(dir, relPath)
	info, err := os.Stat(full)
	if err != nil {
		return nil, ErrRecordNotFound
	}
	res := &PreviewResult{Name: filepath.Base(relPath), Path: relPath, Size: info.Size()}
	switch {
	case strings.HasSuffix(relPath, ".jsonl"):
		res.Kind = "httpIndex"
		if strings.Contains(relPath, nicIndexFile) {
			res.Kind = "nicIndex"
		}
		res.Items, res.Text, res.Truncated = previewJsonl(full)
	case strings.HasSuffix(relPath, "meta.json"):
		res.Kind = "meta"
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		res.Text = string(data)
		res.Truncated = int64(len(data)) > 64<<10
	case strings.HasSuffix(relPath, ".bin"):
		res.Kind = "body"
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		res.Text = previewText(data)
		res.Truncated = int64(len(data)) > 32<<10
	case strings.HasSuffix(relPath, pcapngFile):
		res.Kind = "pcapng"
		res.Text = "二进制 pcapng 文件（Wireshark 可直接打开）"
	default:
		res.Kind = "unknown"
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		res.Text = previewText(data)
		res.Truncated = int64(len(data)) > 32<<10
	}
	return res, nil
}

// ---- 内部工具 ----

func scanJsonl[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	out := make([]T, 0, 256)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), maxBodyReadBytes)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var item T
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue // 损坏行跳过
		}
		out = append(out, item)
	}
	return out, sc.Err()
}

// itoa reader 内部用（strconv 简化封装，避免 platform 包依赖）。
func itoa(n int) string {
	return strconv.Itoa(n)
}

// readBodyFile 读取正文文件并限制大小。
func readBodyFile(root, sessionID, rel string) (string, error) {
	if !safeRelPath(rel) {
		return "", ErrRecordNotFound
	}
	f, err := os.Open(filepath.Join(sessionDir(root, sessionID), rel))
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]byte, maxBodyReadBytes)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return "", err
	}
	return string(buf[:n]), nil
}

// safeRelPath 防路径穿越：仅允许会话目录内相对路径（无 ..、无绝对路径）。
func safeRelPath(rel string) bool {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "\\") {
		return false
	}
	if filepath.IsAbs(rel) {
		return false
	}
	for _, part := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." || part == "." {
			return false
		}
	}
	return true
}

// previewText 文本预览：截断到 32KB。
func previewText(data []byte) string {
	const limit = 32 << 10
	if len(data) > limit {
		return string(data[:limit]) + "\n…(已截断)"
	}
	return string(data)
}

// previewJsonl 读取前 12 行索引 + 汇总文本。
func previewJsonl(path string) (items []PreviewItem, text string, truncated bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), maxBodyReadBytes)
	var lines []string
	for sc.Scan() && len(lines) < 12 {
		lines = append(lines, sc.Text())
	}
	items = make([]PreviewItem, 0, len(lines))
	for i, l := range lines {
		label := "#" + itoa(i+1)
		items = append(items, PreviewItem{Label: label, Line: l, Detail: ""})
	}
	total := strings.Join(lines, "\n")
	truncated = len([]byte(total)) > 32<<10
	return items, previewText([]byte(total)), truncated
}

// jsonlByIDHttp / jsonlByIDNic 具体实现（避免泛型 GetID 约束）。
func jsonlByIDHttp(root, sessionID, id string) (*capturetypes.HttpRecord, error) {
	path := filepath.Join(sessionDir(root, sessionID), httpIndexFile)
	recs, err := scanJsonl[capturetypes.HttpRecord](path)
	if err != nil {
		return nil, err
	}
	for i := range recs {
		if recs[i].ID == id {
			return &recs[i], nil
		}
	}
	return nil, ErrRecordNotFound
}

func jsonlByIDNic(root, sessionID, id string) (*capturetypes.NicPacket, error) {
	path := filepath.Join(sessionDir(root, sessionID), nicIndexFile)
	recs, err := scanJsonl[capturetypes.NicPacket](path)
	if err != nil {
		return nil, err
	}
	for i := range recs {
		if recs[i].ID == id {
			return &recs[i], nil
		}
	}
	return nil, ErrRecordNotFound
}
