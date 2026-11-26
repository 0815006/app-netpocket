// Package nicengine —— 基于 gopacket/pcap 的网卡抓包引擎。
// 接口枚举、BPF 过滤、snaplen 与混杂模式可配；缺 Npcap/权限时返回可识别错误码。
// 捕获与解码实现在 capture_* / decode.go，此处仅做生命周期、节流推送与方向识别编排。
package nicengine

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/gopacket"

	"netpocket/internal/apperr"
	"netpocket/internal/capturetypes"
	"netpocket/internal/platform"
	"netpocket/internal/storage"
)

// Config 网卡引擎启动参数（绑定层从 NicConfig 提取）。
type Config struct {
	InterfaceID  string
	BPFFilter    string
	MaxPackets   int
	SnaplenBytes int
	Promiscuous  bool
}

// captureHandle 抽象 pcap 实时捕获句柄（cgo/no-cgo 分文件各自提供 openCapture 返回）。
// 定义在共享文件，使无 CGO 构建也能编译通过。
type captureHandle interface {
	ReadPacketData() (data []byte, ci gopacket.CaptureInfo, err error)
	SetBPFFilter(expr string) error
	Close()
}

// errCaptureTimeout 表示一次读包超时（无包到达），捕获循环据此继续等待而非终止。
// 由 cgo 实现把 pcap.NextErrorTimeoutExpired 归一化为本哨兵错误，避免共享层依赖 pcap 子包。
var errCaptureTimeout = errors.New("capture timeout")

// Engine 网卡抓包引擎（与代理引擎互不阻塞、独立启停）。
type Engine struct {
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
	running   bool
	paused    atomic.Bool
	dropped   atomic.Int64
	counter   atomic.Int64
	writer    *storage.SessionWriter
	handle    captureHandle
	emitEvent func(event string, payload any)

	pushMu    sync.Mutex
	pushBuf   []any
	pushTimer *time.Timer
}

// NewEngine 构造未启动引擎。
func NewEngine() *Engine { return &Engine{} }

// SetEventEmitter 注入事件推送回调（nic:packet 批量节流推送 / engine:state）。
func (e *Engine) SetEventEmitter(fn func(event string, payload any)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.emitEvent = fn
}

// SetWriter 注入当前活跃会话写入器（录制会话建立后由绑定层设置；nil 表示仅推送不持久化）。
func (e *Engine) SetWriter(w *storage.SessionWriter) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.writer = w
}

func (e *Engine) getWriter() *storage.SessionWriter {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.writer
}

func (e *Engine) emit(event string, payload any) {
	e.mu.Lock()
	fn := e.emitEvent
	e.mu.Unlock()
	if fn != nil {
		fn(event, payload)
	}
}

// ListInterfaces 枚举本机网络接口（经 platform 层；缺 Npcap/CGO 时返回结构化错误码）。
func ListInterfaces() ([]capturetypes.NetworkInterface, error) {
	return platform.Nic().ListInterfaces()
}

// Start 启动捕获会话；缺驱动（Npcap）或权限不足时返回结构化错误码。
func (e *Engine) Start(ctx context.Context, cfg Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return nil // 幂等
	}
	if cfg.InterfaceID == "" {
		return apperr.New(apperr.CodeInternal, "未选择抓包网卡，请先在引擎配置页选择网卡")
	}
	snaplen := cfg.SnaplenBytes
	if snaplen <= 0 {
		snaplen = 2048 // 与 storage/config.go 默认值对齐
	}
	if snaplen > 65535 {
		snaplen = 65535
	}

	h, err := openCapture(cfg.InterfaceID, int32(snaplen), cfg.Promiscuous)
	if err != nil {
		return err // 已是结构化错误码（DRIVER_MISSING / PERMISSION_DENIED / INTERNAL）
	}
	if cfg.BPFFilter != "" {
		if err := h.SetBPFFilter(cfg.BPFFilter); err != nil {
			h.Close()
			return apperr.New(apperr.CodeInternal, "BPF 过滤表达式无效："+err.Error())
		}
	}

	engineCtx, cancel := context.WithCancel(ctx)
	localIPs := localIPSet()

	e.ctx, e.cancel, e.running = engineCtx, cancel, true
	e.paused.Store(false)
	e.dropped.Store(0)
	e.counter.Store(0)
	e.handle = h

	go e.captureLoop(engineCtx, h, localIPs, cfg.MaxPackets, time.Now())
	go e.flushLoop(engineCtx)
	return nil
}

// captureLoop 读包 → 解码 → 落盘 → 节流推送；maxPackets>0 时达到上限自动停止。
func (e *Engine) captureLoop(ctx context.Context, h captureHandle, localIPs map[string]bool, maxPackets int, base time.Time) {
	defer func() {
		// 退出时统一关闭句柄，并重置运行状态。
		e.mu.Lock()
		if e.handle == h {
			e.handle = nil
		}
		e.running = false
		e.mu.Unlock()
		h.Close()
		e.flushPush()
	}()

	for {
		if maxPackets > 0 && e.counter.Load() >= int64(maxPackets) {
			e.emit("engine:state", map[string]any{"engine": "nic", "running": false, "info": "已达最大抓包数上限，捕获自动停止"})
			return
		}
		select {
		case <-ctx.Done():
			return
		default:
		}

		data, ci, err := h.ReadPacketData()
		if err != nil {
			if errors.Is(err, errCaptureTimeout) {
				continue
			}
			// io.EOF（句柄关闭）或真实读错误：结束捕获。
			return
		}
		if len(data) == 0 {
			continue
		}

		idx := e.counter.Add(1)
		pkt := decodePacket(data, ci, localIPs, base, idx)

		if e.paused.Load() {
			e.dropped.Add(1)
			continue
		}

		if w := e.getWriter(); w != nil {
			if err := w.WriteNicPacket(pkt, data, ci.Timestamp); err != nil {
				e.emit("engine:state", map[string]any{"engine": "nic", "error": "网卡包落盘失败：" + err.Error()})
			}
		}

		// 推送轻量副本：rawBytes 按需由详情接口读回，避免列表状态携带大负载。
		pushPkt := *pkt
		pushPkt.RawBytes = nil
		e.pushNic(&pushPkt)
	}
}

// flushLoop 周期性把写入缓冲刷到磁盘（bufio 与 pcapng）。
func (e *Engine) flushLoop(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if w := e.getWriter(); w != nil {
				_ = w.FlushTouched()
			}
		}
	}
}

// Stop 停止捕获并回收 goroutine（ctx 取消 → 捕获循环退出 → 句柄关闭）。
func (e *Engine) Stop() error {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return nil
	}
	e.cancel()
	e.running = false
	h := e.handle
	e.handle = nil
	e.mu.Unlock()

	if h != nil {
		h.Close()
	}
	e.flushPush()
	return nil
}

// Pause 保持监听、暂停写入。
func (e *Engine) Pause() {
	if e.paused.CompareAndSwap(false, true) {
		e.emit("engine:state", map[string]any{"engine": "nic", "paused": true})
	}
}

// Resume 恢复写入，返回暂停期间丢弃的包数。
func (e *Engine) Resume() int64 {
	if e.paused.CompareAndSwap(true, false) {
		e.emit("engine:state", map[string]any{"engine": "nic", "paused": false})
	}
	return e.dropped.Swap(0)
}

// Running 返回运行状态。
func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// Paused 返回暂停写入状态。
func (e *Engine) Paused() bool { return e.paused.Load() }

// ---- 节流推送：200ms 合帧，减少高频抓包下的事件洪峰 ----

func (e *Engine) pushNic(pkt any) {
	e.pushMu.Lock()
	e.pushBuf = append(e.pushBuf, pkt)
	if len(e.pushBuf) == 1 {
		e.pushTimer = time.AfterFunc(200*time.Millisecond, e.flushPush)
	}
	if len(e.pushBuf) >= 64 { // 积压过多立即冲刷
		buf := e.pushBuf
		e.pushBuf = nil
		if e.pushTimer != nil {
			e.pushTimer.Stop()
			e.pushTimer = nil
		}
		e.pushMu.Unlock()
		e.emitNicBatch(buf)
		return
	}
	e.pushMu.Unlock()
}

func (e *Engine) flushPush() {
	e.pushMu.Lock()
	buf := e.pushBuf
	e.pushBuf = nil
	if e.pushTimer != nil {
		e.pushTimer.Stop()
		e.pushTimer = nil
	}
	e.pushMu.Unlock()
	if len(buf) > 0 {
		e.emitNicBatch(buf)
	}
}

func (e *Engine) emitNicBatch(buf []any) {
	for _, pkt := range buf {
		e.emit("nic:packet", pkt)
	}
}

// localIPSet 收集本机 IPv4 地址，用于方向识别（outbound = 源地址为本机）。
func localIPSet() map[string]bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return map[string]bool{}
	}
	m := make(map[string]bool, len(addrs))
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok {
			if ip4 := ipnet.IP.To4(); ip4 != nil {
				m[ip4.String()] = true
			}
		}
	}
	return m
}
