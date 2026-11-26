// export.go —— 会话导出：HAR 1.2 / 结构化 JSON / pcapng（从 capture.pcapng 复制或重建）。
package storage

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"netpocket/internal/capturetypes"
)

// ExportSummary 导出结果（绑定层返回给前端 toast）。
type ExportSummary struct {
	Kind     string `json:"kind"`     // har | json | pcapng
	Path     string `json:"path"`     // 导出文件绝对路径
	Count    int    `json:"count"`    // 导出条数（HTTP 或 NIC）
	FileSize int64  `json:"fileSize"` // 导出文件大小
}

// ExportRecordsToHar 把筛选后的 HTTP 记录导出为 HAR 1.2（Chrome DevTools 可打开）。
// 输出目录：系统「下载」目录不可靠，落在会话根目录 exports/ 下。
func ExportRecordsToHar(root, sessionID string, recordIDs []string) (*ExportSummary, error) {
	dir := sessionDir(root, sessionID)
	if !exists(dir) {
		return nil, ErrSessionNotFound
	}
	records := make([]capturetypes.HttpRecord, 0, len(recordIDs))
	for _, id := range recordIDs {
		rec, err := jsonlByIDHttp(root, sessionID, id)
		if err != nil {
			continue // 记录不存在跳过（容错：导出尽可能多）
		}
		// HAR 正文按需读
		if rec.ReqBodyFile != "" {
			if b, err := readBodyFile(root, sessionID, rec.ReqBodyFile); err == nil {
				rec.RequestBody = b
			}
		}
		if rec.ResBodyFile != "" {
			if b, err := readBodyFile(root, sessionID, rec.ResBodyFile); err == nil {
				rec.ResponseBody = b
			}
		}
		records = append(records, *rec)
	}

	har := buildHar(sessionID, records)
	data, err := json.MarshalIndent(har, "", "  ")
	if err != nil {
		return nil, err
	}
	out, err := writeExport(root, sessionID, ".har", data)
	if err != nil {
		return nil, err
	}
	return &ExportSummary{Kind: "har", Path: out, Count: len(records), FileSize: int64(len(data))}, nil
}

// ExportSessionToJson 导出完整结构化数据：meta + httpRecords + nicPackets。
func ExportSessionToJson(root, sessionID string) (*ExportSummary, error) {
	dir := sessionDir(root, sessionID)
	if !exists(dir) {
		return nil, ErrSessionNotFound
	}
	sess, err := readMeta(dir)
	if err != nil {
		return nil, ErrSessionNotFound
	}
	httpRecs, err := LoadHttpIndex(root, sessionID)
	if err != nil {
		return nil, err
	}
	nicPkts, err := LoadNicIndex(root, sessionID)
	if err != nil {
		return nil, err
	}

	type nicSummary struct {
		Index     int    `json:"index"`
		Timestamp string `json:"timestamp"`
		Src       string `json:"src"`
		Dst       string `json:"dst"`
		Protocol  string `json:"protocol"`
		Length    int    `json:"length"`
		Info      string `json:"info"`
	}
	payload := struct {
		Meta struct {
			FolderName string `json:"folderName"`
			Title      string `json:"title"`
			CreatedAt  string `json:"createdAt"`
			HTTPCount  int    `json:"httpCount"`
			NicCount   int    `json:"nicCount"`
		} `json:"meta"`
		HttpRecords []capturetypes.HttpRecord `json:"httpRecords"`
		NicPackets  []nicSummary              `json:"nicPackets"`
	}{}
	payload.Meta.FolderName = sess.FolderName
	payload.Meta.Title = sess.Title
	payload.Meta.CreatedAt = sess.CreatedAt
	payload.Meta.HTTPCount = len(httpRecs)
	payload.Meta.NicCount = len(nicPkts)
	payload.HttpRecords = httpRecs
	for _, p := range nicPkts {
		s := nicSummary{Index: p.Index, Timestamp: p.Timestamp, Protocol: p.Protocol, Length: p.Length, Info: p.Info}
		if p.SrcPort != nil {
			s.Src = fmt.Sprintf("%s:%d", p.SrcIP, *p.SrcPort)
		} else {
			s.Src = p.SrcIP
		}
		if p.DstPort != nil {
			s.Dst = fmt.Sprintf("%s:%d", p.DstIP, *p.DstPort)
		} else {
			s.Dst = p.DstIP
		}
		payload.NicPackets = append(payload.NicPackets, s)
	}

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, err
	}
	out, err := writeExport(root, sessionID, ".json", data)
	if err != nil {
		return nil, err
	}
	return &ExportSummary{Kind: "json", Path: out, Count: len(httpRecs) + len(nicPkts), FileSize: int64(len(data))}, nil
}

// ExportPacketsToPcapng 导出网卡包：优先复制会话内 capture.pcapng；
// 无 pcapng 文件时从 nic_packets.jsonl 索引重建（rawBytes 丢失时导出失败计数）。
func ExportPacketsToPcapng(root, sessionID string, packetIDs []string) (*ExportSummary, error) {
	dir := sessionDir(root, sessionID)
	if !exists(dir) {
		return nil, ErrSessionNotFound
	}

	src := filepath.Join(dir, pcapngFile)
	// 1. 无筛选且 pcapng 存在 → 直接复制
	if len(packetIDs) == 0 {
		if exists(src) {
			out, err := copyExport(root, sessionID, ".pcapng", src)
			if err != nil {
				return nil, err
			}
			info, _ := os.Stat(out)
			var size int64
			if info != nil {
				size = info.Size()
			}
			return &ExportSummary{Kind: "pcapng", Path: out, Count: 0, FileSize: size}, nil
		}
	}

	// 2. 从索引重建 pcapng
	pkts, err := LoadNicIndex(root, sessionID)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, id := range packetIDs {
		ids[id] = true
	}
	count := 0
	tmpPath := filepath.Join(dir, "export-tmp.pcapng")
	f, err := os.Create(tmpPath)
	if err != nil {
		return nil, fmt.Errorf("storage: 创建导出临时文件失败: %w", err)
	}
	ng, err := newPcapngWriter(f)
	if err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	for i := range pkts {
		p := pkts[i]
		if len(ids) > 0 && !ids[p.ID] {
			continue
		}
		raw := p.RawBytes
		if raw == nil {
			raw, _ = os.ReadFile(filepath.Join(dir, nicRawDir, p.ID+".bin"))
		}
		if len(raw) == 0 {
			continue // 无法还原原始字节的包跳过
		}
		ts := pcapngTime(p)
		if err := ng.WritePacket(simpleCaptureInfo(ts, len(raw)), raw); err == nil {
			count++
		}
	}
	if err := ng.Flush(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}
	out, err := moveExport(root, sessionID, ".pcapng", tmpPath)
	if err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}
	info, _ := os.Stat(out)
	var size int64
	if info != nil {
		size = info.Size()
	}
	return &ExportSummary{Kind: "pcapng", Path: out, Count: count, FileSize: size}, nil
}

// ---- HAR 构造 ----

type harEntry struct {
	StartedDateTime string      `json:"startedDateTime"`
	Time            int64       `json:"time"`
	Request         harRequest  `json:"request"`
	Response        harResponse `json:"response"`
	Cache           struct{}    `json:"cache"`
	Timings         harTimings  `json:"timings"`
}

type harNameValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type harPostData struct {
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

type harContent struct {
	Size     int    `json:"size"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

type harRequest struct {
	Method      string         `json:"method"`
	URL         string         `json:"url"`
	HTTPVersion string         `json:"httpVersion"`
	Headers     []harNameValue `json:"headers"`
	QueryString []harNameValue `json:"queryString"`
	HeadersSize int            `json:"headersSize"`
	BodySize    int64          `json:"bodySize"`
	PostData    *harPostData   `json:"postData,omitempty"`
}

type harResponse struct {
	Status      int            `json:"status"`
	StatusText  string         `json:"statusText"`
	HTTPVersion string         `json:"httpVersion"`
	Headers     []harNameValue `json:"headers"`
	Content     harContent     `json:"content"`
	HeadersSize int            `json:"headersSize"`
	BodySize    int64          `json:"bodySize"`
}

type harTimings struct {
	Send    int64 `json:"send"`
	Wait    int64 `json:"wait"`
	Receive int64 `json:"receive"`
}

func buildHar(sessionID string, records []capturetypes.HttpRecord) map[string]any {
	entries := make([]harEntry, 0, len(records))
	for _, r := range records {
		e := harEntry{
			StartedDateTime: harStartedAt(r),
			Time:            r.DurationMs,
			Request: harRequest{
				Method:      r.Method,
				URL:         r.URL,
				HTTPVersion: "HTTP/1.1",
				Headers:     toNameValues(r.RequestHeaders),
				HeadersSize: -1,
				BodySize:    r.RequestSizeBytes,
			},
			Response: harResponse{
				Status:      r.StatusCode,
				StatusText:  harStatusText(r.StatusCode),
				HTTPVersion: "HTTP/1.1",
				Headers:     toNameValues(r.ResponseHeaders),
				Content: harContent{
					Size:     int(r.ResponseSizeBytes),
					MimeType: r.ContentType,
					Text:     r.ResponseBody,
				},
				HeadersSize: -1,
				BodySize:    r.ResponseSizeBytes,
			},
			Timings: harTimings{Send: 1, Wait: maxInt64(1, r.DurationMs-2), Receive: 1},
		}
		if r.RequestBody != "" {
			e.Request.PostData = &harPostData{MimeType: r.ContentType, Text: r.RequestBody}
		}
		entries = append(entries, e)
	}
	return map[string]any{
		"log": map[string]any{
			"version": "1.2",
			"creator": map[string]string{"name": "NetPocket Portable", "version": "1.0.0"},
			"comment": "Session: " + sessionID,
			"entries": entries,
		},
	}
}

func toNameValues(headers map[string]string) []harNameValue {
	out := make([]harNameValue, 0, len(headers))
	for k, v := range headers {
		out = append(out, harNameValue{Name: k, Value: v})
	}
	return out
}

func harStartedAt(r capturetypes.HttpRecord) string {
	if r.CapturedAtMillis > 0 {
		return time.UnixMilli(r.CapturedAtMillis).UTC().Format(time.RFC3339Nano)
	}
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func harStatusText(code int) string {
	if code >= 400 {
		return "Error"
	}
	return "OK"
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// ---- 导出文件落盘 ----

func writeExport(root, sessionID, ext string, data []byte) (string, error) {
	exportsDir := filepath.Join(sessionDir(root, sessionID), "exports")
	if err := os.MkdirAll(exportsDir, 0o755); err != nil {
		return "", err
	}
	out := filepath.Join(exportsDir, sessionID+ext)
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return "", err
	}
	return out, nil
}

func copyExport(root, sessionID, ext, src string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.CreateTemp(sessionDir(root, sessionID), "export-tmp-*")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(out.Name())
		return "", err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(out.Name())
		return "", err
	}
	return moveExport(root, sessionID, ext, out.Name())
}

func moveExport(root, sessionID, ext, tmpPath string) (string, error) {
	exportsDir := filepath.Join(sessionDir(root, sessionID), "exports")
	if err := os.MkdirAll(exportsDir, 0o755); err != nil {
		return "", err
	}
	out := filepath.Join(exportsDir, sessionID+ext)
	if err := os.Rename(tmpPath, out); err != nil {
		// 跨设备 rename 失败回退为 copy
		data, err2 := os.ReadFile(tmpPath)
		if err2 != nil {
			return "", err
		}
		if err2 := os.WriteFile(out, data, 0o644); err2 != nil {
			return "", err2
		}
		_ = os.Remove(tmpPath)
	}
	return out, nil
}

func pcapngTime(p capturetypes.NicPacket) time.Time {
	if p.CapturedAtNanos > 0 {
		return time.Unix(0, p.CapturedAtNanos)
	}
	return time.Now()
}
