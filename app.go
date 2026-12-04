package main

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"netpocket/internal/apperr"
	"netpocket/internal/capturetypes"
	"netpocket/internal/nicengine"
	"netpocket/internal/platform"
	"netpocket/internal/proxyengine"
	"netpocket/internal/storage"
)

// App 是唯一对前端的绑定面：只做参数校验与转发，禁止在此写业务逻辑。
// 方法命名按业务域分组（见 .roo/rules/rules.md 第 6 节）。
type App struct {
	ctx         context.Context
	rootDir     string
	dirDegraded bool
	httpEngine  *proxyengine.Engine
	nicEngine   *nicengine.Engine

	// 活跃录制会话：两个引擎共享同一写入器（绑定层唯一注入点）。
	sessionMu       sync.Mutex
	activeWriter    *storage.SessionWriter
	activeSessionID string
	systemProxyOn   atomic.Bool
}

func NewApp(rootDir string, dirDegraded bool, httpEngine *proxyengine.Engine) *App {
	return &App{
		rootDir:     rootDir,
		dirDegraded: dirDegraded,
		httpEngine:  httpEngine,
		nicEngine:   nicengine.NewEngine(),
	}
}

// ---- 统一结果结构：{ ok, data, error?: { code, message } } ----

// ErrObj 结构化错误对象，code 与前端引导文案映射表对应。
type ErrObj = apperr.ErrObj

// Result 统一返回结构（Go 泛型 + 驼峰 JSON tag，与前端 services 层对齐）。
type Result[T any] struct {
	OK    bool    `json:"ok"`
	Data  T       `json:"data"`
	Error *ErrObj `json:"error,omitempty"`
}

func okResult[T any](data T) Result[T] { return Result[T]{OK: true, Data: data} }

func errResult[T any](err error) Result[T] {
	return Result[T]{OK: false, Error: apperr.From(err)}
}

// OnStartup 实现 Wails ServiceStartup 生命周期接口（签名须匹配 OnStartup(ctx, options) error）。
func (a *App) OnStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.ctx = ctx
	a.httpEngine.SetEventEmitter(func(event string, payload any) {
		a.emit(event, payload)
	})
	a.httpEngine.SetRootDir(a.rootDir)
	a.nicEngine.SetEventEmitter(func(event string, payload any) {
		a.emit(event, payload)
	})
	return nil
}

func (a *App) emit(event string, payload any) {
	// Wails v3 官方事件推送；app 未就绪（启动早于 Run）时静默忽略本次推送。
	if app := application.Get(); app != nil {
		app.EmitEvent(event, payload)
	}
}

// ---- 环境与元信息 ----

// GetStorageInfo 返回会话数据根目录与降级标记（前端据此提示实际路径）。
func (a *App) GetStorageInfo() Result[storage.StorageInfo] {
	return okResult(storage.StorageInfo{RootDir: a.rootDir, Degraded: a.dirDegraded})
}

// GetEnvChecks 返回环境自检项（WebView2 / Npcap / CA / UAC / 目录可写性）。
func (a *App) GetEnvChecks() Result[[]capturetypes.EnvCheckItem] {
	items, err := platform.CollectEnvChecks(a.rootDir)
	if err != nil {
		return errResult[[]capturetypes.EnvCheckItem](err)
	}
	return okResult(items)
}

// InstallNpcap 使用内嵌安装包一键安装 Npcap（需要管理员授权，安装程序异步执行）。
func (a *App) InstallNpcap() Result[capturetypes.NpcapInstallResult] {
	res, err := platform.InstallNpcap()
	if err != nil {
		return errResult[capturetypes.NpcapInstallResult](err)
	}
	return okResult(res)
}

// ---- 业务配置 ----

// GetProxyConfig 读取代理监听 / CA / Bypass 白名单配置。
func (a *App) GetProxyConfig() Result[capturetypes.ProxyConfig] {
	cfg, err := storage.LoadProxyConfig(a.rootDir)
	if err != nil {
		return errResult[capturetypes.ProxyConfig](err)
	}
	return okResult(cfg)
}

// SaveProxyConfig 持久化代理配置（校验端口范围后落盘 config.json）。
func (a *App) SaveProxyConfig(cfg capturetypes.ProxyConfig) Result[bool] {
	if cfg.ListenPort < 1024 || cfg.ListenPort > 65535 {
		return errResult[bool](apperr.New(apperr.CodeInvalidPort, "监听端口必须在 1024 – 65535 之间"))
	}
	if err := storage.SaveProxyConfig(a.rootDir, cfg); err != nil {
		return errResult[bool](err)
	}
	return okResult(true)
}

// GetNicConfig 读取网卡抓包参数。
func (a *App) GetNicConfig() Result[capturetypes.NicConfig] {
	cfg, err := storage.LoadNicConfig(a.rootDir)
	if err != nil {
		return errResult[capturetypes.NicConfig](err)
	}
	return okResult(cfg)
}

// SaveNicConfig 持久化网卡抓包参数。
func (a *App) SaveNicConfig(cfg capturetypes.NicConfig) Result[bool] {
	if err := storage.SaveNicConfig(a.rootDir, cfg); err != nil {
		return errResult[bool](err)
	}
	return okResult(true)
}

// ---- 引擎启停（结构化错误闭环，禁止 panic / 静默失败） ----

// StartHttpEngine 启动 HTTP/HTTPS 代理引擎。
func (a *App) StartHttpEngine(cfg capturetypes.ProxyConfig) Result[bool] {
	if _, err := a.ensureActiveSession(); err != nil {
		return errResult[bool](err)
	}
	if err := a.httpEngine.Start(a.ctx, proxyengine.Config{
		ListenHost:        string(cfg.ListenHost),
		ListenPort:        cfg.ListenPort,
		HTTPSDecrypt:      cfg.HTTPSDecryptEnabled,
		SystemProxyToggle: false,
		BypassRules:       bypassPatterns(cfg.BypassRules),
	}); err != nil {
		return errResult[bool](err)
	}
	a.emit("engine:state", map[string]any{"engine": "http", "running": true})
	return okResult(true)
}

// StopHttpEngine 停止代理引擎。
func (a *App) StopHttpEngine() Result[bool] {
	if err := a.httpEngine.Stop(); err != nil {
		return errResult[bool](err)
	}
	a.emit("engine:state", map[string]any{"engine": "http", "running": false})
	return okResult(true)
}

// StartNicEngine 启动网卡抓包引擎；缺驱动/权限时返回可识别错误码，不影响 HTTP 引擎。
func (a *App) StartNicEngine(cfg capturetypes.NicConfig) Result[bool] {
	if _, err := a.ensureActiveSession(); err != nil {
		return errResult[bool](err)
	}
	if err := a.nicEngine.Start(a.ctx, nicengine.Config{
		InterfaceID:  cfg.SelectedInterfaceID,
		BPFFilter:    cfg.BPFFilter,
		MaxPackets:   cfg.MaxPackets,
		SnaplenBytes: cfg.SnaplenBytes,
		Promiscuous:  cfg.PromiscuousMode,
	}); err != nil {
		return errResult[bool](err)
	}
	a.emit("engine:state", map[string]any{"engine": "nic", "running": true})
	return okResult(true)
}

// StopNicEngine 停止网卡抓包引擎。
func (a *App) StopNicEngine() Result[bool] {
	if err := a.nicEngine.Stop(); err != nil {
		return errResult[bool](err)
	}
	a.emit("engine:state", map[string]any{"engine": "nic", "running": false})
	return okResult(true)
}

// PauseCapture 暂停写入当前会话（引擎保持监听，新记录丢弃并计数）。
func (a *App) PauseCapture() Result[bool] {
	a.httpEngine.Pause()
	a.nicEngine.Pause()
	return okResult(true)
}

// ResumeCapture 恢复写入，返回暂停期间丢弃的记录数。
func (a *App) ResumeCapture() Result[int64] {
	dropped := a.httpEngine.Resume() + a.nicEngine.Resume()
	return okResult(dropped)
}

// ---- 会话与记录 ----

// ListSessions 列出全部本地会话（只读轻量 meta，不加载记录正文）。
func (a *App) ListSessions() Result[[]capturetypes.SessionFolder] {
	sessions, err := storage.ListSessions(a.rootDir)
	if err != nil {
		return errResult[[]capturetypes.SessionFolder](err)
	}
	return okResult(sessions)
}

// CreateSession 新建录制会话目录。
func (a *App) CreateSession(title string) Result[capturetypes.SessionFolder] {
	sess, err := storage.CreateSession(a.rootDir, title)
	if err != nil {
		return errResult[capturetypes.SessionFolder](err)
	}
	return okResult(*sess)
}

// DeleteSessions 批量删除会话目录（当前活跃会话由前端保证不传入）。
func (a *App) DeleteSessions(ids []string) Result[int] {
	deleted, err := storage.DeleteSessions(a.rootDir, ids)
	if err != nil {
		return errResult[int](err)
	}
	return okResult(deleted)
}

// LoadHttpIndex 顺序扫描会话 http_index.jsonl，返回轻量索引列表（不含正文）。
func (a *App) LoadHttpIndex(sessionID string) Result[[]capturetypes.HttpRecord] {
	records, err := storage.LoadHttpIndex(a.rootDir, sessionID)
	if err != nil {
		if errors.Is(err, storage.ErrSessionNotFound) {
			return errResult[[]capturetypes.HttpRecord](apperr.New(apperr.CodeSessionNotFound, "会话目录不存在"))
		}
		return errResult[[]capturetypes.HttpRecord](err)
	}
	return okResult(records)
}

// GetHttpDetail 按 id 读取单条索引 + 按需读正文文件，禁止全量加载会话。
func (a *App) GetHttpDetail(sessionID string, recordID string) Result[capturetypes.HttpRecord] {
	rec, err := storage.LoadHttpDetail(a.rootDir, sessionID, recordID)
	if err != nil {
		if errors.Is(err, storage.ErrRecordNotFound) {
			return errResult[capturetypes.HttpRecord](apperr.New(apperr.CodeRecordNotFound, "记录不存在或已被清理"))
		}
		return errResult[capturetypes.HttpRecord](err)
	}
	return okResult(*rec)
}

// GetNicPacketDetail 按 id 读取单条网卡包记录（协议树内联）。
func (a *App) GetNicPacketDetail(sessionID string, packetID string) Result[capturetypes.NicPacket] {
	pkt, err := storage.LoadNicPacketDetail(a.rootDir, sessionID, packetID)
	if err != nil {
		return errResult[capturetypes.NicPacket](err)
	}
	return okResult(*pkt)
}

// LoadNicIndex 顺序扫描会话 nic_packets.jsonl，返回网卡包索引列表。
func (a *App) LoadNicIndex(sessionID string) Result[[]capturetypes.NicPacket] {
	packets, err := storage.LoadNicIndex(a.rootDir, sessionID)
	if err != nil {
		if errors.Is(err, storage.ErrSessionNotFound) {
			return errResult[[]capturetypes.NicPacket](apperr.New(apperr.CodeSessionNotFound, "会话目录不存在"))
		}
		return errResult[[]capturetypes.NicPacket](err)
	}
	return okResult(packets)
}

// ListSessionFiles 枚举会话目录内文件清单（文件浏览器数据源，FR-8-4）。
func (a *App) ListSessionFiles(sessionID string) Result[[]storage.PreviewResult] {
	files, err := storage.ListSessionFiles(a.rootDir, sessionID)
	if err != nil {
		if errors.Is(err, storage.ErrSessionNotFound) {
			return errResult[[]storage.PreviewResult](apperr.New(apperr.CodeSessionNotFound, "会话目录不存在"))
		}
		return errResult[[]storage.PreviewResult](err)
	}
	return okResult(files)
}

// PreviewSessionFile 读取会话内单文件预览（文本截断 + 前 N 行条目）。
func (a *App) PreviewSessionFile(sessionID string, relPath string) Result[storage.PreviewResult] {
	res, err := storage.PreviewSessionFile(a.rootDir, sessionID, relPath)
	if err != nil {
		if errors.Is(err, storage.ErrSessionNotFound) {
			return errResult[storage.PreviewResult](apperr.New(apperr.CodeSessionNotFound, "会话目录不存在"))
		}
		if errors.Is(err, storage.ErrRecordNotFound) {
			return errResult[storage.PreviewResult](apperr.New(apperr.CodeRecordNotFound, "文件不存在或已被清理"))
		}
		return errResult[storage.PreviewResult](err)
	}
	return okResult(*res)
}

// CleanupExpiredSessions 清理 7 天前过期归档会话（当前活跃会话豁免，FR-8-1）。
func (a *App) CleanupExpiredSessions() Result[int] {
	deleted, err := storage.CleanupExpiredSessions(a.rootDir)
	if err != nil {
		return errResult[int](err)
	}
	return okResult(deleted)
}

// ListNicInterfaces 枚举本机网卡（经 platform 层，缺 Npcap 时返回结构化错误码）。
func (a *App) ListNicInterfaces() Result[[]capturetypes.NetworkInterface] {
	ifaces, err := platform.Nic().ListInterfaces()
	if err != nil {
		return errResult[[]capturetypes.NetworkInterface](err)
	}
	return okResult(ifaces)
}

// ---- 系统代理与 CA（经 internal/platform 完成，业务层不含 GOOS 判断） ----

// SetSystemProxy 接管 / 还原操作系统 HTTP/HTTPS 代理。
func (a *App) SetSystemProxy(enable bool, host string, port int) Result[bool] {
	if enable {
		if err := platform.SystemProxy().Set(platform.ProxyAddr(host, port)); err != nil {
			return errResult[bool](err)
		}
	} else {
		if err := platform.SystemProxy().Unset(); err != nil {
			return errResult[bool](err)
		}
	}
	a.systemProxyOn.Store(enable)
	return okResult(true)
}

// GetCaInfo 返回本地 CA 证书信息（指纹 / 签发时间 / 系统信任状态）。
func (a *App) GetCaInfo() Result[platform.CaInfo] {
	info, err := platform.LoadCaInfo(a.rootDir)
	if err != nil {
		return errResult[platform.CaInfo](err)
	}
	return okResult(info)
}

// RegenerateCa 重新生成本地 CA 根证书（显式用户操作才允许）。
func (a *App) RegenerateCa() Result[platform.CaInfo] {
	info, err := platform.RegenerateCa(a.rootDir)
	if err != nil {
		return errResult[platform.CaInfo](err)
	}
	return okResult(info)
}

// ---- 活跃会话 / 结束录制 / 导出 / 端口检测 / 退出还原 ----

// ensureActiveSession 惰性建立活跃录制会话：两个引擎共享同一写入器。
// 任一引擎启动前调用；已存在则复用，避免重复建目录。
func (a *App) ensureActiveSession() (*storage.SessionWriter, error) {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.activeWriter != nil {
		return a.activeWriter, nil
	}
	sess, err := storage.CreateSession(a.rootDir, "")
	if err != nil {
		return nil, apperr.New(apperr.CodeDirNotWritable, "创建会话目录失败："+err.Error())
	}
	w, err := storage.NewSessionWriter(a.rootDir, sess.ID, time.Now())
	if err != nil {
		return nil, err
	}
	if err := w.EnablePcapng(); err != nil {
		_ = w.Close()
		return nil, err
	}
	a.activeWriter = w
	a.activeSessionID = sess.ID
	a.httpEngine.SetWriter(w)
	a.nicEngine.SetWriter(w)
	// 引擎启动会惰性建会话：必须把目录名推给前端，
	// 否则前端 activeSessionId 仍为空，详情/导出都会带空会话 ID 而失败。
	a.emit("session:active", map[string]any{"sessionId": sess.ID, "session": *sess})
	return w, nil
}

// EndRecording 结束录制：停止两个引擎、还原系统代理、归档并关闭当前会话。
func (a *App) EndRecording() Result[bool] {
	_ = a.httpEngine.Stop()
	_ = a.nicEngine.Stop()

	if a.systemProxyOn.Swap(false) {
		_ = platform.SystemProxy().Unset()
	}

	a.sessionMu.Lock()
	w := a.activeWriter
	a.activeWriter = nil
	a.activeSessionID = ""
	a.sessionMu.Unlock()

	if w != nil {
		if err := w.SyncMeta("archived"); err != nil {
			return errResult[bool](err)
		}
		if err := w.Close(); err != nil {
			return errResult[bool](err)
		}
	}

	a.httpEngine.SetWriter(nil)
	a.nicEngine.SetWriter(nil)
	a.emit("engine:state", map[string]any{"engine": "http", "running": false})
	a.emit("engine:state", map[string]any{"engine": "nic", "running": false})
	return okResult(true)
}

// GetActiveSessionID 返回当前活跃会话目录名（无则空字符串）。
func (a *App) GetActiveSessionID() Result[string] {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	return okResult(a.activeSessionID)
}

// ExportSession 导出会话（har / json / pcapng），范围由 recordIDs 限定。
func (a *App) ExportSession(sessionID string, kind string, recordIDs []string) Result[storage.ExportSummary] {
	var (
		sum *storage.ExportSummary
		err error
	)
	switch kind {
	case "har":
		sum, err = storage.ExportRecordsToHar(a.rootDir, sessionID, recordIDs)
	case "json":
		sum, err = storage.ExportSessionToJson(a.rootDir, sessionID)
	case "pcapng", "pcap":
		sum, err = storage.ExportPacketsToPcapng(a.rootDir, sessionID, recordIDs)
	default:
		err = apperr.New(apperr.CodeInternal, "不支持的导出类型："+kind)
	}
	if err != nil {
		return errResult[storage.ExportSummary](err)
	}
	return okResult(*sum)
}

// CheckPort 真实探测端口是否可监听（FR-7-2）。
func (a *App) CheckPort(port int) Result[bool] {
	if port < 1024 || port > 65535 {
		return errResult[bool](apperr.New(apperr.CodeInvalidPort, "端口必须在 1024 – 65535 之间"))
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		if isPortInUse(err) {
			return errResult[bool](apperr.New(apperr.CodePortOccupied, "端口 "+strconv.Itoa(port)+" 已被占用"))
		}
		return errResult[bool](apperr.New(apperr.CodeInternal, "端口检测失败："+err.Error()))
	}
	_ = ln.Close()
	return okResult(true)
}

// RunEnvCheck 重新探测单个环境自检项并返回最新结果（FR-9-1）。
func (a *App) RunEnvCheck(id string) Result[capturetypes.EnvCheckItem] {
	items, err := platform.CollectEnvChecks(a.rootDir)
	if err != nil {
		return errResult[capturetypes.EnvCheckItem](err)
	}
	for _, it := range items {
		if it.ID == id {
			return okResult(it)
		}
	}
	return errResult[capturetypes.EnvCheckItem](apperr.New(apperr.CodeInternal, "未知的环境自检项："+id))
}

// ExportCaCert 导出 CA 根证书（NetPocket-Root-CA.crt），返回导出路径（FR-7-8）。
func (a *App) ExportCaCert() Result[string] {
	p, err := platform.ExportCaCert(a.rootDir, "")
	if err != nil {
		return errResult[string](err)
	}
	return okResult(p)
}

// OnShutdown 应用退出钩子：还原系统代理并归档当前会话（NFR-6 正常退出必须还原）。
func (a *App) OnShutdown() error {
	_ = a.httpEngine.Stop()
	_ = a.nicEngine.Stop()
	if a.systemProxyOn.Swap(false) {
		_ = platform.SystemProxy().Unset()
	}
	a.sessionMu.Lock()
	w := a.activeWriter
	a.activeWriter = nil
	a.sessionMu.Unlock()
	if w != nil {
		_ = w.SyncMeta("archived")
		_ = w.Close()
	}
	a.httpEngine.SetWriter(nil)
	a.nicEngine.SetWriter(nil)
	return nil
}

// isPortInUse 判断监听错误是否为端口占用（对齐 proxyengine 的 Windows 文案）。
func isPortInUse(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "address already in use") ||
		strings.Contains(msg, "only one usage") ||
		strings.Contains(msg, "10048")
}

func bypassPatterns(rules []capturetypes.BypassRule) []string {
	patterns := make([]string, 0, len(rules))
	for _, r := range rules {
		if r.Enabled {
			patterns = append(patterns, r.Pattern)
		}
	}
	return patterns
}
