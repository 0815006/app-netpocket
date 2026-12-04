// Package proxyengine —— HTTP/HTTPS 代理抓包引擎生命周期。
// 基于 goproxy + Go 标准库：HTTP 直接转发采集；HTTPS 经动态 CA 做 MITM 解密。
// 长生命周期 goroutine 必须经 ctx 取消退出，禁止裸 go func() 泄漏。
package proxyengine

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elazarl/goproxy"

	"netpocket/internal/apperr"
	"netpocket/internal/storage"
)

// Config 引擎启动参数（绑定层从 ProxyConfig 提取）。
type Config struct {
	ListenHost        string
	ListenPort        int
	HTTPSDecrypt      bool
	SystemProxyToggle bool
	BypassRules       []string
	RootDir           string // 会话数据根目录（CA 在其同级 ca/ 下）
}

// Engine 引擎对外只暴露 Start/Stop/Pause/Resume 幂等方法。
type Engine struct {
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
	running   bool
	paused    atomic.Bool
	dropped   atomic.Int64
	counter   atomic.Int64
	writer    *storage.SessionWriter
	emitEvent func(event string, payload any) // 事件推送回调（Wails Events）

	server   *http.Server
	listener net.Listener
	rootDir  string

	pushMu    sync.Mutex
	pushBuf   []any
	pushTimer *time.Timer
}

// NewEngine 构造未启动引擎。
func NewEngine() *Engine { return &Engine{} }

// SetEventEmitter 注入事件推送回调（http:record / engine:state）。
func (e *Engine) SetEventEmitter(fn func(event string, payload any)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.emitEvent = fn
}

// SetWriter 注入当前活跃会话写入器（录制会话建立后由绑定层设置；nil 表示仅内存不持久化）。
func (e *Engine) SetWriter(w *storage.SessionWriter) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.writer = w
}

// SetRootDir 注入会话数据根目录（CA 路径定位用）。
func (e *Engine) SetRootDir(root string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.rootDir = root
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

// Start 启动代理监听；端口占用等失败必须返回结构化错误，禁止 panic。
func (e *Engine) Start(ctx context.Context, cfg Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return nil // 幂等：重复 Start 视为成功
	}
	if cfg.ListenPort < 1024 || cfg.ListenPort > 65535 {
		return apperr.New(apperr.CodeInvalidPort, "监听端口必须在 1024 – 65535 之间")
	}
	if cfg.ListenHost == "" {
		cfg.ListenHost = "127.0.0.1"
	}
	addr := net.JoinHostPort(cfg.ListenHost, itoaPort(cfg.ListenPort))

	// 端口占用预检：先拿到监听权再交给 http.Server，避免 Serve 内部报错不可识别。
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if isAddrInUse(err) {
			return apperr.New(apperr.CodePortOccupied, "监听端口 "+addr+" 已被占用，请更换端口或关闭占用进程")
		}
		return apperr.New(apperr.CodeInternal, "监听 "+addr+" 失败："+err.Error())
	}

	proxy := goproxy.NewProxyHttpServer()
	proxy.Verbose = false
	proxy.KeepAcceptEncoding = true
	proxy.CertStore = newCertStore()

	// CA 装配：仅在需要 HTTPS 解密时加载绿色目录 CA。
	var tlsCfgFn func(host string, ctx *goproxy.ProxyCtx) (*tls.Config, error)
	if cfg.HTTPSDecrypt {
		ca, err := loadTlsCA(e.rootDir)
		if err != nil {
			_ = ln.Close()
			return apperr.New(apperr.CodeCaNotTrusted, "加载 CA 证书失败（请先完成环境检测并生成/信任 CA）："+err.Error())
		}
		tlsCfgFn = goproxy.TLSConfigFromCA(&ca)
	}

	// CONNECT（HTTPS）分派：Bypass 命中隧道直通，否则按开关 MITM 或透传。
	bypass := compileBypass(cfg.BypassRules)
	proxy.OnRequest().HandleConnectFunc(func(host string, ctx *goproxy.ProxyCtx) (*goproxy.ConnectAction, string) {
		h := stripPort(host)
		if bypass != nil && bypass(h) {
			e.onConnect(host, true, clientIPOf(ctx.Req))
			return goproxy.OkConnect, host // 命中白名单：隧道透传不解密
		}
		if cfg.HTTPSDecrypt && tlsCfgFn != nil {
			return &goproxy.ConnectAction{Action: goproxy.ConnectMitm, TLSConfig: tlsCfgFn}, host
		}
		e.onConnect(host, false, clientIPOf(ctx.Req))
		return goproxy.OkConnect, host // 未开 HTTPS 解密：透传（仅记录 CONNECT 隧道）
	})

	proxy.OnRequest().DoFunc(e.onRequest)
	proxy.OnResponse().DoFunc(e.onResponse)

	engineCtx, cancel := context.WithCancel(ctx)
	srv := &http.Server{Handler: proxy, ReadHeaderTimeout: 30 * time.Second}

	e.ctx, e.cancel, e.running = engineCtx, cancel, true
	e.paused.Store(false)
	e.dropped.Store(0)
	e.counter.Store(0)
	e.server, e.listener = srv, ln

	go func() {
		<-engineCtx.Done()
		_ = srv.Close()
	}()
	go func() {
		err := srv.Serve(ln)
		if err != nil && err != http.ErrServerClosed {
			e.emit("engine:state", map[string]any{"engine": "http", "running": false, "error": "代理服务异常退出：" + err.Error()})
		}
	}()
	go e.flushLoop(engineCtx)
	return nil
}

// flushLoop 周期性把会话写缓冲刷到磁盘。
// 索引经 bufio 缓冲（64KB），仅 HTTP 抓包时若无人周期 Flush，
// 记录会一直滞留内存直到缓冲写满或引擎停止 —— 会话页/详情读盘将看不到数据。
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

// Stop 停止引擎并回收 goroutine（ctx 取消 + listener 关闭）。
func (e *Engine) Stop() error {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return nil // 幂等
	}
	e.cancel()
	e.running = false
	srv, ln := e.server, e.listener
	e.mu.Unlock()

	if srv != nil {
		_ = srv.Close()
	}
	if ln != nil {
		_ = ln.Close()
	}
	// 停止时把索引缓冲落盘，避免最后不足 64KB 的记录滞留内存。
	if w := e.getWriter(); w != nil {
		_ = w.FlushTouched()
	}
	e.flushPush()
	return nil
}

// Pause 保持监听、暂停写入当前会话。
func (e *Engine) Pause() {
	if e.paused.CompareAndSwap(false, true) {
		e.emit("engine:state", map[string]any{"engine": "http", "paused": true})
	}
}

// Resume 恢复写入，返回暂停期间丢弃的记录数。
func (e *Engine) Resume() int64 {
	if e.paused.CompareAndSwap(true, false) {
		e.emit("engine:state", map[string]any{"engine": "http", "paused": false})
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

// ---- 节流推送：200ms 合帧，减少高频录制下的事件洪峰 ----

func (e *Engine) pushHttp(rec any) {
	e.pushMu.Lock()
	e.pushBuf = append(e.pushBuf, rec)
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
		e.emitBatch(buf)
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
		e.emitBatch(buf)
	}
}

func (e *Engine) emitBatch(buf []any) {
	for _, rec := range buf {
		e.emit("http:record", rec)
	}
}

// ---- 工具 ----

func itoaPort(p int) string { return fmt.Sprintf("%d", p) }

func isAddrInUse(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "address already in use") ||
		strings.Contains(msg, "only one usage") || // Windows WSAEADDRINUSE 文案
		strings.Contains(msg, "10048")
}

// compileBypass 编译 Bypass 规则为匹配函数（对齐原型 matchesBypassPattern：*.suffix 后缀或精确，大小写不敏感）。
func compileBypass(rules []string) func(host string) bool {
	type rule struct {
		suffix string // 去 "*." 后的后缀
		exact  string
		wild   bool
	}
	list := make([]rule, 0, len(rules))
	for _, r := range rules {
		r = strings.TrimSpace(strings.ToLower(r))
		if r == "" {
			continue
		}
		if strings.HasPrefix(r, "*.") {
			list = append(list, rule{wild: true, suffix: r[2:]})
		} else {
			list = append(list, rule{exact: r})
		}
	}
	if len(list) == 0 {
		return nil
	}
	return func(host string) bool {
		host = strings.ToLower(strings.TrimSpace(host))
		for _, r := range list {
			if r.wild {
				if host == r.suffix || strings.HasSuffix(host, "."+r.suffix) {
					return true
				}
			} else if host == r.exact {
				return true
			}
		}
		return false
	}
}

var _ = os.Getenv // 预留：系统代理环境变量读取（Todo 6 系统代理开关接线）
