// recorder.go —— 报文采集：OnRequest/OnResponse 装配 HttpRecord、正文 tee 捕获、WS 帧记录。
// 正文捕获铁律：转发流全量放行，仅捕获侧截顶 8MB，绝不截断真实流量。
package proxyengine

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/elazarl/goproxy"

	"netpocket/internal/capturetypes"
	"netpocket/internal/platform"
)

const maxBodyCaptureBytes = 8 << 20 // 捕获侧上限 8MB（转发流不受影响）

// reqState 请求阶段暂存态（经 ProxyCtx.UserData 传到 OnResponse 完成一条记录）。
type reqState struct {
	rec         *capturetypes.HttpRecord
	startAt     time.Time
	requestBody *tapBuffer
	isWs        bool
}

// ---- CA 装配（platform 层生成/复用 → tls.Certificate 注入 MITM） ----

func loadTlsCA(rootDir string) (tls.Certificate, error) {
	pair, err := platform.EnsureCa(rootDir)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{pair.Certificate.Raw}, PrivateKey: pair.PrivateKey}, nil
}

// certStore 内存缓存 MITM 动态签发的叶子证书（goproxy CertStorage 接口），省重复 RSA 签名 CPU。
type certStore struct {
	mu    sync.Mutex
	cache map[string]*tls.Certificate
}

func newCertStore() *certStore { return &certStore{cache: map[string]*tls.Certificate{}} }

func (s *certStore) Fetch(hostname string, gen func() (*tls.Certificate, error)) (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.cache[hostname]; ok {
		return c, nil
	}
	c, err := gen()
	if err != nil {
		return nil, err
	}
	s.cache[hostname] = c
	return c, nil
}

// ---- tee 捕获缓冲：全量计数、截顶存副本 ----

type tapBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	total int64
	cap   int
}

func (t *tapBuffer) write(p []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.total += int64(len(p))
	if t.buf.Len() < t.cap {
		room := t.cap - t.buf.Len()
		if room > len(p) {
			room = len(p)
		}
		t.buf.Write(p[:room])
	}
}

func (t *tapBuffer) snapshot() (string, int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String(), t.total
}

// tapReader 转发全量字节的同时旁路复制到 tapBuffer（请求体捕获）。
type tapReader struct {
	r   io.Reader
	tap *tapBuffer
}

func (t *tapReader) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if n > 0 {
		t.tap.write(p[:n])
	}
	return n, err
}

// respBodyTap 响应体捕获：包装原 Body，EOF/Close 时以真实字节数完结记录（SSE/大文件不缓冲等待）。
type respBodyTap struct {
	rc      io.ReadCloser
	rec     *capturetypes.HttpRecord
	st      *reqState
	eng     *Engine
	tap     *tapBuffer
	setGzip bool
	done    bool
}

func (t *respBodyTap) Read(p []byte) (int, error) {
	n, err := t.rc.Read(p)
	if n > 0 {
		t.tap.write(p[:n])
	}
	if err == io.EOF && !t.done {
		t.finish()
	}
	return n, err
}

func (t *respBodyTap) Close() error {
	if !t.done {
		t.finish()
	}
	return t.rc.Close()
}

func (t *respBodyTap) finish() {
	t.done = true
	body, total := t.tap.snapshot()
	t.rec.ResponseBody = body
	t.rec.ResponseSizeBytes = total
	t.rec.DurationMs = time.Since(t.st.startAt).Milliseconds()
	t.eng.finalize(t.rec)
}

// ---- OnRequest：建立记录骨架 + 请求体 tee 捕获 ----

func (e *Engine) onRequest(r *http.Request, ctx *goproxy.ProxyCtx) (*http.Request, *http.Response) {
	startAt := time.Now()
	isWs := headerHas(r.Header, "upgrade", "websocket")
	host := stripPort(r.URL.Host)
	if host == "" {
		host = stripPort(r.Host)
	}
	scheme := "http"
	if r.URL.Scheme == "https" || r.TLS != nil {
		scheme = "https"
	}

	rec := &capturetypes.HttpRecord{
		ID:               recordID(ctx.Session),
		Timestamp:        startAt.Format("2006-01-02 15:04:05.000"),
		CapturedAtMillis: startAt.UnixMilli(),
		Method:           r.Method,
		Protocol:         classifyProtocol(scheme, isWs),
		Host:             host,
		Path:             r.URL.Path,
		URL:              fullURL(scheme, r),
		ContentType:      r.Header.Get("Content-Type"),
		RequestHeaders:   flattenHeaders(r.Header),
		Direction:        "outbound",
		ClientIP:         clientIPOf(r),
		Gzipped:          strings.Contains(strings.ToLower(r.Header.Get("Content-Encoding")), "gzip"),
	}

	// 请求体 tee：全量转发、截顶捕获；总字节数在响应完结时读取。
	reqTap := &tapBuffer{cap: maxBodyCaptureBytes}
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = io.NopCloser(&tapReader{r: r.Body, tap: reqTap})
	}
	rec.RequestHeaders["Content-Encoding"] = r.Header.Get("Content-Encoding")

	ctx.UserData = &reqState{rec: rec, startAt: startAt, requestBody: reqTap, isWs: isWs}
	return r, nil
}

// ---- OnResponse：补全响应字段；普通响应挂 EOF 完结 tap，WS 升级挂帧嗅探 ----

func (e *Engine) onResponse(resp *http.Response, ctx *goproxy.ProxyCtx) *http.Response {
	st, _ := ctx.UserData.(*reqState)
	if st == nil || st.rec == nil {
		return resp
	}
	rec := st.rec
	reqBody, reqTotal := st.requestBody.snapshot()
	rec.RequestBody = reqBody
	rec.RequestSizeBytes = reqTotal

	if resp == nil { // 上游连接失败：仍落一条骨架记录，前端可见失败项
		rec.DurationMs = time.Since(st.startAt).Milliseconds()
		rec.ResponseHeaders = map[string]string{}
		rec.StatusCode = 0
		e.finalize(rec)
		return resp
	}

	rec.StatusCode = resp.StatusCode
	rec.ResponseHeaders = flattenHeaders(resp.Header)
	if ct := resp.Header.Get("Content-Type"); ct != "" && rec.ContentType == "" {
		rec.ContentType = ct
	}
	if enc := strings.ToLower(resp.Header.Get("Content-Encoding")); strings.Contains(enc, "gzip") {
		rec.Gzipped = true
	}

	// WebSocket 升级：Body 是 io.ReadWriter（对端原始连接），包一层帧嗅探后立即完结索引记录。
	if st.isWs && resp.StatusCode == http.StatusSwitchingProtocols {
		if rw, ok := resp.Body.(io.ReadWriter); ok {
			sniff := newWsSniffer(rec.ID, e.onWsFrame)
			resp.Body = &wsBody{ReadWriter: sniff.wrap(rw), closer: resp.Body}
			rec.DurationMs = time.Since(st.startAt).Milliseconds()
			e.finalize(rec)
			return resp
		}
	}

	// 普通响应：挂 EOF 完结 tap（转发流照常 stream 到客户端，SSE/大文件不缓冲）。
	if resp.Body != nil && resp.Body != http.NoBody {
		tap := &tapBuffer{cap: maxBodyCaptureBytes}
		resp.Body = &respBodyTap{rc: resp.Body, rec: rec, st: st, eng: e, tap: tap}
		return resp
	}

	// 无响应体（204/304/HEAD）：立即完结。
	rec.DurationMs = time.Since(st.startAt).Milliseconds()
	e.finalize(rec)
	return resp
}

// onConnect CONNECT 决策即落 TUNNEL 记录（bypass 直通 / 未开解密透传；MITM 则等内层请求再记 HTTPS/WS）。
func (e *Engine) onConnect(host string, bypassed bool, clientIP string) {
	h := stripPort(host)
	startAt := time.Now()
	ct := "tunnel/https"
	note := "HTTPS 隧道透传：未启用解密"
	if bypassed {
		ct = "tunnel/bypass"
		note = "HTTPS 隧道直通：命中绕过白名单规则，未执行 MITM 解密"
	}
	rec := &capturetypes.HttpRecord{
		ID:               recordID(time.Now().UnixNano()),
		Timestamp:        startAt.Format("2006-01-02 15:04:05.000"),
		CapturedAtMillis: startAt.UnixMilli(),
		Method:           "CONNECT",
		Protocol:         "TUNNEL",
		StatusCode:       200,
		Host:             h,
		Path:             host,
		URL:              "https://" + host,
		ContentType:      ct,
		DurationMs:       0,
		Direction:        "inbound",
		ClientIP:         clientIP,
		RequestHeaders:   map[string]string{"Host": host},
		ResponseHeaders:  map[string]string{"X-NetPocket-Action": note},
		ResponseBody:     "[" + note + "]",
		Bypassed:         bypassed,
	}
	e.finalize(rec)
}

// finalize 写入存储并节流推送；暂停则丢弃计数。
func (e *Engine) finalize(rec *capturetypes.HttpRecord) {
	if e.paused.Load() {
		e.dropped.Add(1)
		return
	}
	e.counter.Add(1)
	rec.Index = int(e.counter.Load())

	if w := e.getWriter(); w != nil {
		if err := w.WriteHttpRecord(rec); err != nil {
			e.emit("engine:state", map[string]any{"engine": "http", "running": true, "error": "写入会话失败：" + err.Error()})
		}
	}
	push := *rec
	push.RequestBody = ""
	push.ResponseBody = ""
	e.pushHttp(push)
}

// onWsFrame 增量落盘 WS 帧（WS 记录 finalize 时索引已写入）。
func (e *Engine) onWsFrame(recID string, fr capturetypes.WsFrame) {
	if e.paused.Load() {
		e.dropped.Add(1)
		return
	}
	if w := e.getWriter(); w != nil {
		if err := w.PushWsFrame(recID, fr); err != nil {
			e.emit("engine:state", map[string]any{"engine": "http", "running": true, "error": "写入 WS 帧失败：" + err.Error()})
		}
	}
}

// ---- 记录工具 ----

func recordID(session int64) string {
	return fmt.Sprintf("r-%d-%d", session, time.Now().UnixNano()%1_000_000)
}

func stripPort(s string) string {
	host, _, err := net.SplitHostPort(s)
	if err != nil {
		return s
	}
	return host
}

func fullURL(scheme string, r *http.Request) string {
	u := *r.URL
	if u.Scheme == "" {
		u.Scheme = scheme
	}
	if u.Host == "" {
		u.Host = r.Host
	}
	return u.String()
}

func classifyProtocol(scheme string, isWs bool) string {
	if isWs {
		if scheme == "https" {
			return "WSS"
		}
		return "WS"
	}
	if scheme == "https" {
		return "HTTPS"
	}
	return "HTTP"
}

func flattenHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, vs := range h {
		out[k] = strings.Join(vs, ", ")
	}
	return out
}

func headerHas(h http.Header, name, want string) bool {
	for _, v := range h[http.CanonicalHeaderKey(name)] {
		for _, p := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(p), want) {
				return true
			}
		}
	}
	return false
}

func clientIPOf(r *http.Request) string {
	if r == nil || r.RemoteAddr == "" {
		return ""
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---- WebSocket 帧捕获（RFC6455，MITM 后为明文） ----

type wsBody struct {
	io.ReadWriter
	closer io.Closer
}

func (b *wsBody) Close() error { return b.closer.Close() }

type wsSniffer struct {
	recID string
	emit  func(recID string, fr capturetypes.WsFrame)
	c2s   *wsStream
	s2c   *wsStream
}

func newWsSniffer(recID string, emit func(string, capturetypes.WsFrame)) *wsSniffer {
	return &wsSniffer{recID: recID, emit: emit, c2s: &wsStream{dir: "send"}, s2c: &wsStream{dir: "recv"}}
}

// wrap 返回一个 ReadWriter：Read 解析服务端→客户端帧，Write 解析客户端→服务端帧。
func (s *wsSniffer) wrap(rw io.ReadWriter) io.ReadWriter { return &wsRW{rw: rw, s: s} }

type wsRW struct {
	rw io.ReadWriter
	s  *wsSniffer
}

func (w *wsRW) Read(p []byte) (int, error) {
	n, err := w.rw.Read(p)
	if n > 0 {
		w.s.s2c.feed(p[:n], w.s)
	}
	return n, err
}

func (w *wsRW) Write(p []byte) (int, error) {
	n, err := w.rw.Write(p)
	if n > 0 {
		w.s.c2s.feed(p[:n], w.s)
	}
	return n, err
}

type wsStream struct {
	dir string
	buf []byte
}

func (st *wsStream) feed(chunk []byte, s *wsSniffer) {
	st.buf = append(st.buf, chunk...)
	for {
		fr, consumed, ok := parseWsFrame(st.buf, st.dir, s.recID)
		if !ok {
			if len(st.buf) > 1<<20 { // 解析长时间不出帧则截断缓冲，防内存堆积
				st.buf = st.buf[len(st.buf)-256:]
			}
			return
		}
		st.buf = st.buf[consumed:]
		if fr != nil {
			s.emit(s.recID, *fr)
		}
	}
}

// parseWsFrame 尝试从 buf 头解析一帧；不完整返回 ok=false 等待更多字节。
func parseWsFrame(buf []byte, dir, recID string) (*capturetypes.WsFrame, int, bool) {
	if len(buf) < 2 {
		return nil, 0, false
	}
	b0, b1 := buf[0], buf[1]
	opcode := b0 & 0x0F
	masked := b1&0x80 != 0
	length := uint64(b1 & 0x7F)
	pos := 2
	if length == 126 {
		if len(buf) < pos+2 {
			return nil, 0, false
		}
		length = uint64(buf[pos])<<8 | uint64(buf[pos+1])
		pos += 2
	} else if length == 127 {
		if len(buf) < pos+8 {
			return nil, 0, false
		}
		length = uint64(buf[pos])<<56 | uint64(buf[pos+1])<<48 | uint64(buf[pos+2])<<40 | uint64(buf[pos+3])<<32 |
			uint64(buf[pos+4])<<24 | uint64(buf[pos+5])<<16 | uint64(buf[pos+6])<<8 | uint64(buf[pos+7])
		pos += 8
	}
	var maskKey []byte
	if masked {
		if len(buf) < pos+4 {
			return nil, 0, false
		}
		maskKey = buf[pos : pos+4]
		pos += 4
	}
	total := pos + int(length)
	if len(buf) < total || total < pos { // 防御病态 length 溢出
		return nil, 0, false
	}
	payload := buf[pos:total]
	if masked {
		decoded := make([]byte, len(payload))
		for i := range payload {
			decoded[i] = payload[i] ^ maskKey[i%4]
		}
		payload = decoded
	}

	op := map[byte]string{0x1: "text", 0x2: "binary", 0x9: "ping", 0xA: "pong"}[opcode]
	if op == "" { // close/continuation 等不入帧表，但正常消费字节
		return nil, total, true
	}
	fr := &capturetypes.WsFrame{
		ID:        fmt.Sprintf("%s-ws-%d", recID, time.Now().UnixNano()),
		Time:      time.Now().Format("2006-01-02 15:04:05.000"),
		Direction: dir,
		Opcode:    op,
		SizeBytes: int64(len(payload)),
	}
	if op == "text" {
		fr.Payload = string(payload)
	} else {
		fr.Payload = base64.StdEncoding.EncodeToString(payload)
	}
	return fr, total, true
}
