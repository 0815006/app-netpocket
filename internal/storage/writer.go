// writer.go —— 会话写入器：jsonl 索引追加写 + 载荷文件 + pcapng 流式落盘。
// 引擎通过 SessionWriter 写入，各引擎各持独立 writer（互不阻塞）。
package storage

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"io"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcapgo"

	"netpocket/internal/capturetypes"
)

const (
	httpIndexFile = "http_index.jsonl"
	nicIndexFile  = "nic_packets.jsonl"
	bodiesDir     = "http_bodies"
	nicRawDir     = "nic_raw"
	pcapngFile    = "capture.pcapng"

	// maxRawInline 超过该字节数的网卡包 rawBytes 不入 jsonl（独立 bin 文件引用）。
	maxRawInline = 1024
)

// SessionWriter 单会话写入器：线程安全，追加写索引与载荷文件。
type SessionWriter struct {
	mu        sync.Mutex
	dir       string
	root      string
	httpF     *os.File
	nicF      *os.File
	httpBw    *bufio.Writer
	nicBw     *bufio.Writer
	pcapW     *pcapgo.NgWriter
	pcapFile  *os.File
	httpCount atomic.Int64
	nicCount  atomic.Int64
	sizeBytes atomic.Int64
	baseTime  time.Time

	// 上次写入 meta.json 的计数快照（避免无变化时每秒重写）
	metaHTTP int
	metaNic  int
	metaSize int64
}

// NewSessionWriter 打开（或创建）会话目录的追加写入器。
func NewSessionWriter(root, sessionID string, base time.Time) (*SessionWriter, error) {
	dir := sessionDir(root, sessionID)
	if !exists(dir) {
		return nil, ErrSessionNotFound
	}
	w := &SessionWriter{dir: dir, root: root, baseTime: base}

	httpF, err := os.OpenFile(filepath.Join(dir, httpIndexFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("storage: 打开 http_index.jsonl 失败: %w", err)
	}
	w.httpF = httpF
	w.httpBw = bufio.NewWriterSize(httpF, 64*1024)

	nicF, err := os.OpenFile(filepath.Join(dir, nicIndexFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		_ = httpF.Close()
		return nil, fmt.Errorf("storage: 打开 nic_packets.jsonl 失败: %w", err)
	}
	w.nicF = nicF
	w.nicBw = bufio.NewWriterSize(nicF, 64*1024)

	if err := os.MkdirAll(filepath.Join(dir, bodiesDir), 0o755); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("storage: 创建 http_bodies 目录失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, nicRawDir), 0o755); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("storage: 创建 nic_raw 目录失败: %w", err)
	}
	return w, nil
}

// WriteHttpRecord 写入一条 HTTP 记录：正文落 http_bodies/、轻量索引追加 jsonl。
// 返回填充了文件引用与计数后的记录副本（供引擎推送前端）。
func (w *SessionWriter) WriteHttpRecord(rec *capturetypes.HttpRecord) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if len(rec.WsFrames) > 0 {
		if err := w.writeWsFramesLocked(rec.ID, rec.WsFrames); err != nil {
			return err
		}
		rec.WsFrames = nil
	}

	// 1. 正文写独立文件（写完即关）
	if b := rec.RequestBody; b != "" {
		name := "req-" + rec.ID + ".bin"
		if err := os.WriteFile(filepath.Join(w.dir, bodiesDir, name), []byte(b), 0o644); err != nil {
			return fmt.Errorf("storage: 写请求体文件失败: %w", err)
		}
		w.sizeBytes.Add(int64(len(b)))
		rec.ReqBodyFile = bodiesDir + "/" + name
	}
	if b := rec.ResponseBody; b != "" {
		name := "res-" + rec.ID + ".bin"
		if err := os.WriteFile(filepath.Join(w.dir, bodiesDir, name), []byte(b), 0o644); err != nil {
			return fmt.Errorf("storage: 写响应体文件失败: %w", err)
		}
		w.sizeBytes.Add(int64(len(b)))
		rec.ResBodyFile = bodiesDir + "/" + name
	}

	// 2. 索引行（不含正文，正文字段 omitempty 置空）
	idx := *rec
	idx.RequestBody = ""
	idx.ResponseBody = ""
	line, err := json.Marshal(&idx)
	if err != nil {
		return fmt.Errorf("storage: 序列化 HTTP 索引行失败: %w", err)
	}
	if _, err := w.httpBw.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("storage: 追加 http_index.jsonl 失败: %w", err)
	}
	w.httpCount.Add(1)
	w.sizeBytes.Add(int64(len(line)))
	return nil
}

// WriteNicPacket 写入一条网卡包记录：rawBytes 超阈值落独立 bin 文件、索引追加 jsonl。
// 同时向 capture.pcapng 流式写包（若已启用）。
// PushWsFrame 追加单条 WebSocket 帧到 http_bodies/ws-<id>.jsonl（升级后随连接生命周期增量落盘）。
// recID 为对应 HTTP 记录的 ID。
func (w *SessionWriter) PushWsFrame(recID string, fr capturetypes.WsFrame) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if recID == "" {
		return fmt.Errorf("storage: WS 帧缺少所属记录 ID")
	}
	return w.appendWsFrameLocked(recID, fr)
}

func (w *SessionWriter) appendWsFrameLocked(recID string, fr capturetypes.WsFrame) error {
	p := filepath.Join(w.dir, bodiesDir, wsFramesFileName(recID))
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("storage: 打开 WS 帧文件失败: %w", err)
	}
	defer func() { _ = f.Close() }()
	line, err := json.Marshal(&fr)
	if err != nil {
		return fmt.Errorf("storage: 序列化 WS 帧失败: %w", err)
	}
	n, err := f.Write(append(line, '\n'))
	w.sizeBytes.Add(int64(n))
	return err
}

func (w *SessionWriter) writeWsFramesLocked(recID string, frames []capturetypes.WsFrame) error {
	for _, fr := range frames {
		if err := w.appendWsFrameLocked(recID, fr); err != nil {
			return err
		}
	}
	return nil
}

func wsFramesFileName(recID string) string { return "ws-" + recID + ".jsonl" }

// WriteNicPacket 写入一条网卡包记录：rawBytes 超阈值落独立 bin 文件、索引追加 jsonl。
func (w *SessionWriter) WriteNicPacket(pkt *capturetypes.NicPacket, raw []byte, ts time.Time) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	// 1. pcapng 原始包流
	if w.pcapW != nil {
		ci := simpleCaptureInfo(ts, len(raw))
		if err := w.pcapW.WritePacket(ci, raw); err != nil {
			return fmt.Errorf("storage: 写 capture.pcapng 失败: %w", err)
		}
		w.sizeBytes.Add(int64(len(raw)) + 32)
	}

	// 2. 大载荷独立文件
	idx := *pkt
	if len(raw) > maxRawInline {
		name := pkt.ID + ".bin"
		if err := os.WriteFile(filepath.Join(w.dir, nicRawDir, name), raw, 0o644); err != nil {
			return fmt.Errorf("storage: 写网卡包原始字节文件失败: %w", err)
		}
		w.sizeBytes.Add(int64(len(raw)))
		idx.RawBytes = nil
	} else {
		idx.RawBytes = raw
	}

	// 3. 索引行
	line, err := json.Marshal(&idx)
	if err != nil {
		return fmt.Errorf("storage: 序列化网卡包索引行失败: %w", err)
	}
	if _, err := w.nicBw.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("storage: 追加 nic_packets.jsonl 失败: %w", err)
	}
	w.nicCount.Add(1)
	w.sizeBytes.Add(int64(len(line)))
	return nil
}

// EnablePcapng 初始化（或复用）capture.pcapng 流式写入。
func (w *SessionWriter) EnablePcapng() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pcapW != nil {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(w.dir, pcapngFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("storage: 打开 capture.pcapng 失败: %w", err)
	}
	ng, err := pcapgo.NewNgWriter(f, layers.LinkTypeEthernet)
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("storage: 初始化 pcapng writer 失败: %w", err)
	}
	w.pcapFile = f
	w.pcapW = ng
	return nil
}

// FlushTouched 周期性把缓冲刷到磁盘（引擎节流协程调用）。
// 同时把计数写回 meta.json，使会话列表在录制过程中即可见实时条数与占用
// （否则 meta 只在归档时更新，录制期间列表恒显示 0）。
func (w *SessionWriter) FlushTouched() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.httpBw.Flush(); err != nil {
		return err
	}
	if err := w.nicBw.Flush(); err != nil {
		return err
	}
	if w.pcapW != nil {
		if err := w.pcapW.Flush(); err != nil {
			return err
		}
	}
	return w.syncMetaLocked("")
}

// SyncMeta 把计数与状态写回 meta.json。
func (w *SessionWriter) SyncMeta(status string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.syncMetaLocked(status)
}

// syncMetaLocked 调用方须已持有 w.mu。
// 计数无变化时跳过写盘，避免每秒重写 meta.json（录制期高频 flush）。
func (w *SessionWriter) syncMetaLocked(status string) error {
	httpCount := int(w.httpCount.Load())
	nicCount := int(w.nicCount.Load())
	size := w.sizeBytes.Load()
	if status == "" && httpCount == w.metaHTTP && nicCount == w.metaNic && size == w.metaSize {
		return nil
	}
	sess, err := readMeta(w.dir)
	if err != nil {
		return err
	}
	sess.HTTPCount = httpCount
	sess.NicCount = nicCount
	sess.SizeBytes = size
	sess.UpdatedAt = nowStamp()
	if status != "" {
		sess.Status = status
	}
	if err := writeMeta(w.dir, sess); err != nil {
		return err
	}
	w.metaHTTP, w.metaNic, w.metaSize = httpCount, nicCount, size
	return nil
}

// Counts 返回当前写入计数（http, nic）。
func (w *SessionWriter) Counts() (int, int) {
	return int(w.httpCount.Load()), int(w.nicCount.Load())
}

// Close 关闭全部句柄并写回 meta.json（幂等）。
func (w *SessionWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	var firstErr error
	if w.pcapW != nil {
		if err := w.pcapW.Flush(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if w.pcapFile != nil {
		if err := w.pcapFile.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		w.pcapFile = nil
	}
	w.pcapW = nil
	if w.httpBw != nil {
		if err := w.httpBw.Flush(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if w.httpF != nil {
		if err := w.httpF.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		w.httpF = nil
	}
	if w.nicBw != nil {
		if err := w.nicBw.Flush(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if w.nicF != nil {
		if err := w.nicF.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		w.nicF = nil
	}
	// Close 后 meta 已由调用方（引擎停止时）经 SyncMeta 写回，此处不再重复。
	return firstErr
}

func nowStamp() string { return time.Now().Format("2006-01-02 15:04:05") }

// newPcapngWriter 导出重建用：初始化 pcapng NgWriter（LINKTYPE_ETHERNET）。
func newPcapngWriter(w io.Writer) (*pcapgo.NgWriter, error) {
	return pcapgo.NewNgWriter(w, layers.LinkTypeEthernet)
}

func simpleCaptureInfo(ts time.Time, snapLen int) gopacket.CaptureInfo {
	return gopacket.CaptureInfo{
		Timestamp:     ts,
		CaptureLength: snapLen,
		Length:        snapLen,
	}
}
